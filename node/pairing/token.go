package pairing

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

const (
	tokenScheme     = "ghost"
	tokenHost       = "pair"
	tokenVersion    = "1"
	tokenDevicePath = "/device/"
	tokenSecretSize = 32
	maxTokenAddrs   = 16
	maxJoinAddrs    = 4
	maxTokenLen     = 8192
)

// Token is the one-time join credential shown by the device that wants to join
// an account. It carries the joining device, its listen addresses and a secret;
// the account master scans the serialized link and sends the first pairing
// frame.
type Token struct {
	PeerID  types.PeerID
	Name    string
	Desktop bool
	Addrs   []multiaddr.Multiaddr
	Secret  []byte
}

// NewToken returns a joining-device token. The secret is a 32-byte one-time
// value; the addresses are the joining device's listen addresses; desktop marks
// the web and desktop clients.
func NewToken(
	peerID types.PeerID,
	name string,
	desktop bool,
	addrs []multiaddr.Multiaddr,
	secret []byte,
) (Token, error) {
	if len(secret) != tokenSecretSize {
		return Token{}, fmt.Errorf("pairing secret must be %d bytes", tokenSecretSize)
	}
	if len(addrs) == 0 {
		return Token{}, errors.New("join token has no addresses")
	}
	if len(addrs) > maxTokenAddrs {
		return Token{}, fmt.Errorf("join token has more than %d addresses", maxTokenAddrs)
	}
	if err := validPeer(peerID); err != nil {
		return Token{}, err
	}

	name = strings.TrimSpace(name)
	if len(name) > identity.MaxDeviceName {
		return Token{}, identity.ErrDeviceNameTooLong
	}

	return Token{
		PeerID:  peerID,
		Name:    name,
		Desktop: desktop,
		Addrs:   append([]multiaddr.Multiaddr(nil), addrs...),
		Secret:  append([]byte(nil), secret...),
	}, nil
}

// String returns the ghost://pair/device link.
func (t Token) String() string {
	u := url.URL{
		Scheme: tokenScheme,
		Host:   tokenHost,
		Path:   tokenDevicePath + string(t.PeerID),
	}
	q := url.Values{
		"v":      {tokenVersion},
		"secret": {base64.RawURLEncoding.EncodeToString(t.Secret)},
	}
	if t.Name != "" {
		q.Set("name", t.Name)
	}
	if t.Desktop {
		q.Set("desktop", "1")
	}
	for _, addr := range t.Addrs {
		q.Add("addr", addr.String())
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// ParseToken parses a ghost://pair/device link.
func ParseToken(raw string) (Token, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Token{}, errors.New("join token is empty")
	}
	if len(raw) > maxTokenLen {
		return Token{}, errors.New("join token is too long")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return Token{}, fmt.Errorf("failed to parse join token: %w", err)
	}
	if u.Scheme != tokenScheme || u.Host != tokenHost {
		return Token{}, errors.New("invalid join token: expected a ghost://pair link")
	}
	if v := u.Query().Get("v"); v != "" && v != tokenVersion {
		return Token{}, fmt.Errorf("invalid join token: unsupported version %q", v)
	}

	peerID := types.PeerID(strings.TrimPrefix(u.Path, tokenDevicePath))
	if peerID == "" || peerID == types.PeerID(u.Path) || strings.Contains(string(peerID), "/") {
		return Token{}, errors.New("invalid join token: bad device peer id")
	}

	secret, err := base64.RawURLEncoding.DecodeString(u.Query().Get("secret"))
	if err != nil {
		return Token{}, fmt.Errorf("invalid join token secret: %w", err)
	}

	addrs, err := parseTokenAddrs(u.Query()["addr"])
	if err != nil {
		return Token{}, err
	}

	return NewToken(peerID, u.Query().Get("name"), u.Query().Get("desktop") == "1", addrs, secret)
}

// selectTokenAddrs keeps the addresses a peer may actually dial. Loopback and
// unspecified endpoints are dropped because another device cannot reach them;
// duplicate paths to one IP over the same transport add QR density without
// adding a connection option.
func selectTokenAddrs(addrs []multiaddr.Multiaddr) []multiaddr.Multiaddr {
	selected := collectTokenAddrs(addrs, false)
	if len(selected) == 0 {
		// A loopback-only host is a same-machine pairing; keep it usable when
		// there is nothing else to dial.
		selected = collectTokenAddrs(addrs, true)
	}
	return selected
}

func collectTokenAddrs(addrs []multiaddr.Multiaddr, includeLoopback bool) []multiaddr.Multiaddr {
	seen := make(map[string]struct{}, len(addrs))
	out := make([]multiaddr.Multiaddr, 0, maxJoinAddrs)
	for _, addr := range addrs {
		if !includeLoopback && !reachableTokenAddr(addr) {
			continue
		}
		key := tokenAddrKey(addr)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, addr)
		if len(out) == maxJoinAddrs {
			break
		}
	}
	return out
}

// reachableTokenAddr reads the address already carried by the multiaddr. It
// does not enumerate interfaces: Android denies that and libp2p then reports
// loopback. node.deviceIPs already discovers the LAN endpoints by a UDP probe
// before binding, so they are present in host.Addrs() when the token is built.
func reachableTokenAddr(addr multiaddr.Multiaddr) bool {
	if ip, err := addr.ValueForProtocol(multiaddr.P_IP4); err == nil {
		return ip != "0.0.0.0" && !strings.HasPrefix(ip, "127.") && !strings.HasPrefix(ip, "169.254.")
	}
	if ip, err := addr.ValueForProtocol(multiaddr.P_IP6); err == nil {
		ip = strings.ToLower(ip)
		return ip != "::" && ip != "::1" && !strings.HasPrefix(ip, "fe80:")
	}
	return true
}

func tokenAddrKey(addr multiaddr.Multiaddr) string {
	var host string
	if ip, err := addr.ValueForProtocol(multiaddr.P_IP4); err == nil {
		host = "ip4/" + ip
	} else if ip, err := addr.ValueForProtocol(multiaddr.P_IP6); err == nil {
		host = "ip6/" + strings.ToLower(ip)
	} else {
		return addr.String()
	}

	transport := "udp"
	if _, err := addr.ValueForProtocol(multiaddr.P_TCP); err == nil {
		transport = "tcp"
	}
	return host + "/" + transport
}

func parseTokenAddrs(raw []string) ([]multiaddr.Multiaddr, error) {
	if len(raw) == 0 {
		return nil, errors.New("join token has no addresses")
	}
	if len(raw) > maxTokenAddrs {
		return nil, fmt.Errorf("join token has more than %d addresses", maxTokenAddrs)
	}

	addrs := make([]multiaddr.Multiaddr, 0, len(raw))
	for _, value := range raw {
		addr, err := multiaddr.NewMultiaddr(value)
		if err != nil {
			return nil, fmt.Errorf("invalid join token address %q: %w", value, err)
		}
		addrs = append(addrs, addr)
	}
	return addrs, nil
}

func validPeer(peerID types.PeerID) error {
	if !domain.IsPeerID(string(peerID)) {
		return fmt.Errorf("invalid pairing peer id %q", peerID)
	}
	if _, err := peerID.Decode(); err != nil {
		return fmt.Errorf("invalid pairing peer id: %w", err)
	}
	return nil
}
