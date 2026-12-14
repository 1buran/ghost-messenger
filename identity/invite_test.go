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
	if u.Scheme != inviteScheme || u.Host != inviteHost {
		t.Fatalf("❌ invite scheme/host = %q/%q, want %q/%q", u.Scheme, u.Host, inviteScheme, inviteHost)
	}
	if u.Path != "/"+string(accountID) {
		t.Fatalf("❌ invite path = %q, want /%s", u.Path, accountID)
	}
	if got := u.Query().Get("v"); got != inviteVersion {
		t.Fatalf("❌ invite version = %q, want %q", got, inviteVersion)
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
}

func TestAccountInviteOmitsPlaceholderAndLongAlias(t *testing.T) {
	t.Parallel()

	accountPub, accountID := newAccountKey(t)
	node := newPeerID(t)

	for _, alias := range []string{"", "ghost-AbCdEf12345", strings.Repeat("a", maxInviteAlias+1)} {
		link := AccountInvite(accountID, accountPub, node, alias)
		u, err := url.Parse(link)
		if err != nil {
			t.Fatal("❌ failed to parse invite:", err)
		}
		if got := u.Query().Get("name"); got != "" {
			t.Fatalf("❌ invite name = %q for alias %q, want it omitted", got, alias)
		}
	}
}

func TestParseInviteDropsInvalidAlias(t *testing.T) {
	t.Parallel()

	accountPub, accountID := newAccountKey(t)
	node := newPeerID(t)

	for _, name := range []string{"abcd", "ghost-AbCdEf12345", strings.Repeat("a", maxInviteAlias+1)} {
		u := url.URL{Scheme: inviteScheme, Host: inviteHost, Path: "/" + string(accountID)}
		u.RawQuery = url.Values{
			"v":    {inviteVersion},
			"key":  {base64.RawURLEncoding.EncodeToString(accountPub)},
			"node": {string(node)},
			"name": {name},
		}.Encode()

		invite, err := ParseInviteLink(u.String())
		if err != nil {
			t.Fatal("❌ failed to parse invite:", err)
		}
		if invite.Alias != "" {
			t.Fatalf("❌ ParseInvite(name=%q) alias = %q, want empty", name, invite.Alias)
		}
	}
}

func TestParseInviteLinkRejectsBadLinks(t *testing.T) {
	t.Parallel()

	accountPub, accountID := newAccountKey(t)
	node := newPeerID(t)
	rawKey := base64.RawURLEncoding.EncodeToString(accountPub)

	tests := []struct {
		name string
		link string
	}{
		{name: "empty", link: ""},
		{name: "bare peer", link: string(node)},
		{name: "v1 link", link: "ghost://add/" + string(node) + "?v=1&name=Alice"},
		{name: "missing version", link: "ghost://add/" + string(accountID) + "?key=" + rawKey + "&node=" + string(node)},
		{name: "other scheme", link: "https://add/" + string(accountID)},
		{name: "other host", link: "ghost://contact/" + string(accountID)},
		{name: "unsupported version", link: "ghost://add/" + string(accountID) + "?v=3"},
		{name: "missing account id", link: "ghost://add/?v=2&key=" + rawKey + "&node=" + string(node)},
		{name: "bad account key", link: "ghost://add/" + string(accountID) + "?v=2&key=bad&node=" + string(node)},
		{name: "bad node", link: "ghost://add/" + string(accountID) + "?v=2&key=" + rawKey + "&node=not-a-peer"},
		{name: "missing node", link: "ghost://add/" + string(accountID) + "?v=2&key=" + rawKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := ParseInviteLink(tt.link); err == nil {
				t.Fatalf("❌ ParseInviteLink(%q) succeeded, want an error", tt.link)
			}
		})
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
		"v":    {inviteVersion},
		"key":  {base64.RawURLEncoding.EncodeToString(accountPub)},
		"node": {string(node)},
	}.Encode()
	if _, err := ParseInviteLink(u.String()); err == nil {
		t.Fatal("❌ an account key for another account parsed successfully")
	}
}
