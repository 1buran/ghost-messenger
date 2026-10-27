package identity

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/types"
)

const (
	inviteScheme  = "ghost"
	inviteHost    = "add"
	inviteVersion = "1"

	// maxInviteAlias bounds the name carried by an invite. ValidateAlias has no
	// upper bound, and an invite is arbitrary input from another client.
	maxInviteAlias = 64
)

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

// ParseInvite parses a ghost:// invite link or a bare peer ID. The returned
// alias is empty when the link carries no usable name; the peer is still valid
// in that case.
func ParseInvite(raw string) (types.PeerID, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", errors.New("invalid invite link: empty value")
	}

	if validPeer(types.PeerID(raw)) {
		return types.PeerID(raw), "", nil
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("failed to parse invite link: %w", err)
	}
	if u.Scheme != inviteScheme || u.Host != inviteHost {
		return "", "", errors.New("invalid invite link: expected a ghost://add link or a peer id")
	}
	if v := u.Query().Get("v"); v != "" && v != inviteVersion {
		return "", "", fmt.Errorf("invalid invite link: unsupported version %q", v)
	}

	peer := types.PeerID(strings.TrimPrefix(u.Path, "/"))
	if !validPeer(peer) {
		return "", "", errors.New("invalid invite link: bad peer id")
	}

	alias := strings.TrimSpace(u.Query().Get("name"))
	if !validInviteAlias(alias) {
		alias = ""
	}

	return peer, alias, nil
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
