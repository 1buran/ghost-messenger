package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/identity"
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

type fakeContactSource struct {
	aliases map[types.GhostID]string
	peers   map[types.GhostID]types.PeerID
}

func (f fakeContactSource) Alias(id types.GhostID) string { return f.aliases[id] }
func (f fakeContactSource) PeerID(id types.GhostID) types.PeerID {
	return f.peers[id]
}

func TestShareOwnIdentity(t *testing.T) {
	t.Parallel()

	ownPeer := newPeerID(t)
	ownGhost := types.GhostID("AbCdEf12345")
	contacts := fakeContactSource{
		aliases: map[types.GhostID]string{ownGhost: "Alice"},
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share", nil)
	rr := httptest.NewRecorder()
	Share(ownPeer, ownGhost, contacts)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Fatalf("❌ Content-Type = %q, want text/plain; charset=utf-8", ct)
	}

	peer, alias, err := identity.ParseInvite(rr.Body.String())
	if err != nil {
		t.Fatal("❌ failed to parse the shared link:", err)
	}
	if peer != ownPeer || alias != "Alice" {
		t.Fatalf("❌ invite = (%q, %q), want (%q, Alice)", peer, alias, ownPeer)
	}
}

func TestShareSavedContact(t *testing.T) {
	t.Parallel()

	ownPeer := newPeerID(t)
	ownGhost := types.GhostID("AbCdEf12345")
	contactGhost := types.GhostID("ZzYyXx98765")
	contactPeer := newPeerID(t)
	contacts := fakeContactSource{
		aliases: map[types.GhostID]string{contactGhost: "Bobby"},
		peers:   map[types.GhostID]types.PeerID{contactGhost: contactPeer},
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share?id="+string(contactGhost), nil)
	rr := httptest.NewRecorder()
	Share(ownPeer, ownGhost, contacts)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}

	peer, alias, err := identity.ParseInvite(rr.Body.String())
	if err != nil {
		t.Fatal("❌ failed to parse the shared link:", err)
	}
	if peer != contactPeer || alias != "Bobby" {
		t.Fatalf("❌ invite = (%q, %q), want (%q, Bobby)", peer, alias, contactPeer)
	}
}

func TestShareQR(t *testing.T) {
	t.Parallel()

	ownPeer := newPeerID(t)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share/qr", nil)
	rr := httptest.NewRecorder()
	ShareQR(ownPeer, "AbCdEf12345", fakeContactSource{})(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("❌ Content-Type = %q, want image/png", ct)
	}
	if !bytes.HasPrefix(rr.Body.Bytes(), []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("❌ body is not a PNG: %x", rr.Body.Bytes()[:min(8, rr.Body.Len())])
	}
}

func TestShareUnknownContact(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share?id=missing", nil)
	rr := httptest.NewRecorder()
	Share(newPeerID(t), "AbCdEf12345", fakeContactSource{})(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestShareQRUnknownContact(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share/qr?id=missing", nil)
	rr := httptest.NewRecorder()
	ShareQR(newPeerID(t), "AbCdEf12345", fakeContactSource{})(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestShareWithoutNodePeer(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share", nil)
	rr := httptest.NewRecorder()
	Share("", "AbCdEf12345", fakeContactSource{})(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusServiceUnavailable)
	}
}
