package identity

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/types"
)

const (
	inviteScheme         = "ghost"
	inviteHost           = "add"
	inviteVersion        = "1"
	inviteVersionAccount = "2"

	// maxInviteAlias bounds the name carried by an invite. ValidateAlias has no
	// upper bound, and an invite is arbitrary input from another client.
	maxInviteAlias = 64
)

// InviteLink is a parsed ghost://add invite. Version 1 carries a transport peer
// ID; version 2 carries the account identity and a reachable node.
type InviteLink struct {
	Version    int
	AccountID  types.GhostID
	AccountPub []byte
	Node       types.PeerID
	Alias      string
}

// Invite returns a shareable ghost://add/<peerID>?v=1&name=<alias> link. The
// alias is included only when it is a real user alias: an internal placeholder
// such as ghost-... carries no information for the recipient.
func Invite(peer types.PeerID, alias string) string {
	if peer == "" {
		return ""
	}

	u := url.URL{Scheme: inviteScheme, Host: inviteHost, Path: "/" + string(peer)}
	q := url.Values{"v": {inviteVersion}}
	if validInviteAlias(alias) {
		q.Set("name", alias)
	}
	u.RawQuery = q.Encode()

	return u.String()
}

// AccountInvite returns a ghost://add/<accountID>?v=2&key=...&node=... link.
// The account public key proves the account ID; node is one device that can
// reach the account. The alias is included only when it is a real user alias.
func AccountInvite(accountID types.GhostID, accountPub []byte, node types.PeerID, alias string) string {
	if accountID == "" || len(accountPub) == 0 || node == "" {
		return ""
	}
	pub, err := crypto.UnmarshalPublicKey(accountPub)
	if err != nil {
		return ""
	}
	derived, err := AccountID(pub)
	if err != nil || derived != accountID {
		return ""
	}

	u := url.URL{Scheme: inviteScheme, Host: inviteHost, Path: "/" + string(accountID)}
	q := url.Values{
		"v":    {inviteVersionAccount},
		"key":  {base64.RawURLEncoding.EncodeToString(accountPub)},
		"node": {string(node)},
	}
	if validInviteAlias(alias) {
		q.Set("name", alias)
	}
	u.RawQuery = q.Encode()

	return u.String()
}

// ParseInvite parses a version 1 ghost:// invite link or a bare peer ID. The
// returned alias is empty when the link carries no usable name; the peer is
// still valid in that case.
func ParseInvite(raw string) (types.PeerID, string, error) {
	invite, err := ParseInviteLink(raw)
	if err != nil {
		return "", "", err
	}
	if invite.Version != 1 {
		return "", "", errors.New("invalid invite link: expected a version 1 add link")
	}
	return invite.Node, invite.Alias, nil
}

// ParseInviteLink parses a version 1 or version 2 ghost://add link, or a bare
// peer ID. The returned alias is empty when the link carries no usable name.
func ParseInviteLink(raw string) (InviteLink, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return InviteLink{}, errors.New("invalid invite link: empty value")
	}

	if validPeer(types.PeerID(raw)) {
		return InviteLink{Version: 1, Node: types.PeerID(raw)}, nil
	}

	u, err := url.Parse(raw)
	if err != nil {
		return InviteLink{}, fmt.Errorf("failed to parse invite link: %w", err)
	}
	if u.Scheme != inviteScheme || u.Host != inviteHost {
		return InviteLink{}, errors.New("invalid invite link: expected a ghost://add link or a peer id")
	}

	switch v := u.Query().Get("v"); v {
	case "", inviteVersion:
		peer := types.PeerID(strings.TrimPrefix(u.Path, "/"))
		if !validPeer(peer) {
			return InviteLink{}, errors.New("invalid invite link: bad peer id")
		}
		return InviteLink{Version: 1, Node: peer, Alias: inviteAlias(u)}, nil
	case inviteVersionAccount:
		return parseAccountInvite(u)
	default:
		return InviteLink{}, fmt.Errorf("invalid invite link: unsupported version %q", v)
	}
}

// parseAccountInvite parses a version 2 invite and checks that the account key
// derives the account ID.
func parseAccountInvite(u *url.URL) (InviteLink, error) {
	accountID := types.GhostID(strings.TrimPrefix(u.Path, "/"))
	if accountID == "" {
		return InviteLink{}, errors.New("invalid invite link: missing account id")
	}

	rawKey, err := base64.RawURLEncoding.DecodeString(u.Query().Get("key"))
	if err != nil {
		return InviteLink{}, errors.New("invalid invite link: bad account key")
	}
	pub, err := crypto.UnmarshalPublicKey(rawKey)
	if err != nil {
		return InviteLink{}, errors.New("invalid invite link: bad account key")
	}
	derived, err := AccountID(pub)
	if err != nil || derived != accountID {
		return InviteLink{}, errors.New("invalid invite link: account key does not match the account id")
	}

	node := types.PeerID(u.Query().Get("node"))
	if !validPeer(node) {
		return InviteLink{}, errors.New("invalid invite link: bad node peer id")
	}

	return InviteLink{
		Version:    2,
		AccountID:  accountID,
		AccountPub: rawKey,
		Node:       node,
		Alias:      inviteAlias(u),
	}, nil
}

// inviteAlias returns the usable alias of an invite, or an empty string.
func inviteAlias(u *url.URL) string {
	alias := strings.TrimSpace(u.Query().Get("name"))
	if !validInviteAlias(alias) {
		return ""
	}
	return alias
}

// validPeer checks the cheap base58 shape first and then asks libp2p to decode
// the key, so a string that only looks like a peer ID is not accepted.
func validPeer(peer types.PeerID) bool {
	if !domain.IsPeerID(string(peer)) {
		return false
	}
	if _, err := peer.Decode(); err != nil {
		return false
	}
	return true
}

// validInviteAlias reports whether an alias from an invite can be used as a
// display name. An invalid name is dropped, not treated as a broken invite: the
// peer is the part that matters.
func validInviteAlias(alias string) bool {
	return alias != "" && len(alias) <= maxInviteAlias && domain.ValidateAlias(alias) == nil
}
