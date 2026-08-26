package types

import (
	"crypto/rand"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

func TestPeerIDDecode(t *testing.T) {
	t.Parallel()

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	id, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		t.Fatal("❌", err)
	}

	decoded, err := PeerID(id.String()).Decode()
	if err != nil {
		t.Fatalf("❌ Decode(%q) error = %v", id, err)
	}
	if decoded != id {
		t.Fatalf("❌ Decode(%q) = %q, want the original peer ID", id, decoded)
	}
}

func TestPeerIDDecodeInvalid(t *testing.T) {
	t.Parallel()

	for _, s := range []PeerID{"", "not-base58!", "12D3"} {
		if _, err := s.Decode(); err == nil {
			t.Fatalf("❌ Decode(%q) succeeded, want error", s)
		}
	}
}
