package pairing_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/pairing"
	"github.com/1buran/ghost-messenger/types"
)

func TestTokenRoundTrip(t *testing.T) {
	t.Parallel()

	key := newTestKey(t)
	peerID, err := identity.DevicePeerID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	addr, err := multiaddr.NewMultiaddr("/ip4/127.0.0.1/tcp/4001")
	if err != nil {
		t.Fatal("❌", err)
	}
	secret := bytes.Repeat([]byte{7}, 32)

	token, err := pairing.NewToken(peerID, "Phone", true, []multiaddr.Multiaddr{addr}, secret)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !strings.Contains(token.String(), "/device/") {
		t.Fatalf("❌ token link = %q, want a /device/ path", token.String())
	}
	got, err := pairing.ParseToken(token.String())
	if err != nil {
		t.Fatal("❌", err)
	}

	if got.PeerID != token.PeerID {
		t.Fatalf("❌ peer id = %q, want %q", got.PeerID, token.PeerID)
	}
	if got.Name != token.Name {
		t.Fatalf("❌ name = %q, want %q", got.Name, token.Name)
	}
	if !got.Desktop {
		t.Fatal("❌ desktop flag changed during the round trip")
	}
	if len(got.Addrs) != 1 || got.Addrs[0].String() != addr.String() {
		t.Fatalf("❌ addresses = %v, want [%s]", got.Addrs, addr)
	}
	if !bytes.Equal(got.Secret, secret) {
		t.Fatal("❌ pairing secret changed during the round trip")
	}
}

func TestTokenRejectsBadValues(t *testing.T) {
	t.Parallel()

	key := newTestKey(t)
	peerID, err := identity.DevicePeerID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	addr, err := multiaddr.NewMultiaddr("/ip4/127.0.0.1/tcp/4001")
	if err != nil {
		t.Fatal("❌", err)
	}

	if _, err := pairing.NewToken(peerID, "Phone", false, []multiaddr.Multiaddr{addr}, []byte("short")); err == nil {
		t.Fatal("❌ NewToken accepted a short secret")
	}
	if _, err := pairing.NewToken(peerID, "Phone", false, nil, bytes.Repeat([]byte{1}, 32)); err == nil {
		t.Fatal("❌ NewToken accepted a token without addresses")
	}
	if _, err := pairing.NewToken(types.PeerID("not-a-peer"), "Phone", false, []multiaddr.Multiaddr{addr},
		bytes.Repeat([]byte{1}, 32)); err == nil {
		t.Fatal("❌ NewToken accepted an invalid peer id")
	}
	if _, err := pairing.NewToken(peerID, strings.Repeat("a", 65), false, []multiaddr.Multiaddr{addr},
		bytes.Repeat([]byte{1}, 32)); err == nil {
		t.Fatal("❌ NewToken accepted an oversized device name")
	}
	if _, err := pairing.ParseToken("https://pair/device/" + string(peerID)); err == nil {
		t.Fatal("❌ ParseToken accepted a non-ghost scheme")
	}
}
