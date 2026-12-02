package identity

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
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

func newAccountKey(t *testing.T) ([]byte, types.GhostID) {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌ failed to generate account key:", err)
	}
	pub, err := crypto.MarshalPublicKey(key.GetPublic())
	if err != nil {
		t.Fatal("❌ failed to marshal account key:", err)
	}
	id, err := AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌ failed to derive account id:", err)
	}
	return pub, id
}

func TestAccountInviteRoundTrip(t *testing.T) {
	t.Parallel()

	accountPub, accountID := newAccountKey(t)
	node := newPeerID(t)
	link := AccountInvite(accountID, accountPub, node, "Alice")

	u, err := url.Parse(link)
	if err != nil {
		t.Fatal("❌ failed to parse account invite:", err)
	}
	if u.Path != "/"+string(accountID) {
		t.Fatalf("❌ invite path = %q, want /%s", u.Path, accountID)
	}
	if got := u.Query().Get("v"); got != inviteVersionAccount {
		t.Fatalf("❌ invite version = %q, want %q", got, inviteVersionAccount)
	}
	if got := u.Query().Get("node"); got != string(node) {
		t.Fatalf("❌ invite node = %q, want %q", got, node)
	}
	if got := u.Query().Get("name"); got != "Alice" {
		t.Fatalf("❌ invite name = %q, want Alice", got)
	}

	invite, err := ParseInviteLink(link)
	if err != nil {
		t.Fatal("❌ failed to parse the account invite:", err)
	}
	if invite.Version != 2 || invite.AccountID != accountID || invite.Node != node ||
		invite.Alias != "Alice" || !bytes.Equal(invite.AccountPub, accountPub) {
		t.Fatalf("❌ invite = %+v, want account %q node %q", invite, accountID, node)
	}
	if _, _, err := ParseInvite(link); err == nil {
		t.Fatal("❌ a version 2 link parsed as a version 1 invite")
	}
}

func TestAccountInviteRejectsKeyMismatch(t *testing.T) {
	t.Parallel()

	accountPub, _ := newAccountKey(t)
	_, otherID := newAccountKey(t)
	node := newPeerID(t)
	if link := AccountInvite(otherID, accountPub, node, "Alice"); link != "" {
		t.Fatal("❌ AccountInvite built a link for a mismatched account key")
	}

	u := url.URL{Scheme: inviteScheme, Host: inviteHost, Path: "/" + string(otherID)}
	u.RawQuery = url.Values{
		"v":    {inviteVersionAccount},
		"key":  {base64.RawURLEncoding.EncodeToString(accountPub)},
		"node": {string(node)},
	}.Encode()
	if _, err := ParseInviteLink(u.String()); err == nil {
		t.Fatal("❌ an account key for another account parsed successfully")
	}
}

func TestParseInviteLinkAcceptsV1(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	invite, err := ParseInviteLink(Invite(peer, "Alice"))
	if err != nil {
		t.Fatal("❌ failed to parse a version 1 invite:", err)
	}
	if invite.Version != 1 || invite.Node != peer || invite.Alias != "Alice" {
		t.Fatalf("❌ invite = %+v, want node %q alias Alice", invite, peer)
	}
}
