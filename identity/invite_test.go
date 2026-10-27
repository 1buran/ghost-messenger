package identity

import (
	"crypto/rand"
	"net/url"
	"strings"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/types"
)

func newPeerID(t *testing.T) types.PeerID {
	t.Helper()

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌ failed to generate key:", err)
	}
	id, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		t.Fatal("❌ failed to derive peer id:", err)
	}
	return types.PeerID(id.String())
}

func TestInviteRoundTrip(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	link := Invite(peer, "Alice")

	u, err := url.Parse(link)
	if err != nil {
		t.Fatal("❌ failed to parse invite:", err)
	}
	if u.Scheme != inviteScheme || u.Host != inviteHost {
		t.Fatalf("❌ invite scheme/host = %q/%q, want %q/%q", u.Scheme, u.Host, inviteScheme, inviteHost)
	}
	if u.Path != "/"+string(peer) {
		t.Fatalf("❌ invite path = %q, want /%s", u.Path, peer)
	}
	if got := u.Query().Get("v"); got != inviteVersion {
		t.Fatalf("❌ invite version = %q, want %q", got, inviteVersion)
	}
	if got := u.Query().Get("name"); got != "Alice" {
		t.Fatalf("❌ invite name = %q, want Alice", got)
	}

	parsedPeer, alias, err := ParseInvite(link)
	if err != nil {
		t.Fatal("❌ failed to parse round-trip invite:", err)
	}
	if parsedPeer != peer || alias != "Alice" {
		t.Fatalf("❌ ParseInvite = (%q, %q), want (%q, Alice)", parsedPeer, alias, peer)
	}
}

func TestInviteOmitsPlaceholderAndLongAlias(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)

	for _, alias := range []string{"", "ghost-AbCdEf12345", strings.Repeat("a", maxInviteAlias+1)} {
		link := Invite(peer, alias)
		u, err := url.Parse(link)
		if err != nil {
			t.Fatal("❌ failed to parse invite:", err)
		}
		if got := u.Query().Get("name"); got != "" {
			t.Fatalf("❌ invite name = %q for alias %q, want it omitted", got, alias)
		}
	}
}

func TestParseInviteAcceptsBarePeerID(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	got, alias, err := ParseInvite(string(peer))
	if err != nil {
		t.Fatal("❌ failed to parse bare peer id:", err)
	}
	if got != peer || alias != "" {
		t.Fatalf("❌ ParseInvite = (%q, %q), want (%q, \"\")", got, alias, peer)
	}
}

func TestParseInviteDropsInvalidAlias(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	base := "ghost://add/" + string(peer) + "?v=1&name="

	for _, name := range []string{"abcd", "ghost-AbCdEf12345", strings.Repeat("a", maxInviteAlias+1)} {
		got, alias, err := ParseInvite(base + url.QueryEscape(name))
		if err != nil {
			t.Fatal("❌ failed to parse invite:", err)
		}
		if got != peer || alias != "" {
			t.Fatalf("❌ ParseInvite(name=%q) = (%q, %q), want (%q, \"\")", name, got, alias, peer)
		}
	}
}

func TestParseInviteRejectsBadLinks(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)

	tests := []struct {
		name string
		link string
	}{
		{name: "empty", link: ""},
		{name: "other scheme", link: "https://add/" + string(peer)},
		{name: "other host", link: "ghost://contact/" + string(peer)},
		{name: "bad version", link: "ghost://add/" + string(peer) + "?v=2"},
		{name: "bad peer", link: "ghost://add/not-a-peer"},
		{name: "missing peer", link: "ghost://add/"},
	}

	for _, tt := range tests {
		if _, _, err := ParseInvite(tt.link); err == nil {
			t.Fatalf("❌ ParseInvite(%q) succeeded, want an error", tt.link)
		}
	}
}
