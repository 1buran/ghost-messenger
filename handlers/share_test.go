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

func newAccount(t *testing.T) ([]byte, types.GhostID) {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌ failed to generate account key:", err)
	}
	pub, err := crypto.MarshalPublicKey(key.GetPublic())
	if err != nil {
		t.Fatal("❌ failed to marshal account key:", err)
	}
	id, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌ failed to derive account id:", err)
	}
	return pub, id
}

type fakeContactSource struct {
	aliases     map[types.GhostID]string
	accountPubs map[types.GhostID][]byte
	peers       map[types.GhostID]types.PeerID
}

func (f fakeContactSource) Alias(id types.GhostID) string { return f.aliases[id] }
func (f fakeContactSource) AccountPub(id types.GhostID) ([]byte, bool, error) {
	pub, ok := f.accountPubs[id]
	return pub, ok, nil
}
func (f fakeContactSource) PeerID(id types.GhostID) types.PeerID {
	return f.peers[id]
}

func TestShareOwnIdentity(t *testing.T) {
	t.Parallel()

	accountPub, ownGhost := newAccount(t)
	ownPeer := newPeerID(t)
	contacts := fakeContactSource{
		aliases: map[types.GhostID]string{ownGhost: "Alice"},
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share", nil)
	rr := httptest.NewRecorder()
	Share(ownPeer, ownGhost, accountPub, contacts)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Fatalf("❌ Content-Type = %q, want text/plain; charset=utf-8", ct)
	}

	invite, err := identity.ParseInviteLink(rr.Body.String())
	if err != nil {
		t.Fatal("❌ failed to parse the shared link:", err)
	}
	if invite.Version != 2 || invite.AccountID != ownGhost || invite.Node != ownPeer ||
		invite.Alias != "Alice" || !bytes.Equal(invite.AccountPub, accountPub) {
		t.Fatalf("❌ invite = %+v, want account %q node %q", invite, ownGhost, ownPeer)
	}
}

func TestShareSavedAccountContact(t *testing.T) {
	t.Parallel()

	ownPub, ownGhost := newAccount(t)
	contactPub, contactGhost := newAccount(t)
	contactPeer := newPeerID(t)
	contacts := fakeContactSource{
		aliases:     map[types.GhostID]string{contactGhost: "Bobby"},
		accountPubs: map[types.GhostID][]byte{contactGhost: contactPub},
		peers:       map[types.GhostID]types.PeerID{contactGhost: contactPeer},
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share?id="+string(contactGhost), nil)
	rr := httptest.NewRecorder()
	Share(newPeerID(t), ownGhost, ownPub, contacts)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}

	invite, err := identity.ParseInviteLink(rr.Body.String())
	if err != nil {
		t.Fatal("❌ failed to parse the shared link:", err)
	}
	if invite.Version != 2 || invite.AccountID != contactGhost || invite.Node != contactPeer ||
		invite.Alias != "Bobby" || !bytes.Equal(invite.AccountPub, contactPub) {
		t.Fatalf("❌ invite = %+v, want account %q node %q", invite, contactGhost, contactPeer)
	}
}

func TestShareSavedNodeDerivedContact(t *testing.T) {
	t.Parallel()

	ownPub, ownGhost := newAccount(t)

	// A bot or a master device uses its node key as its account key: the node
	// derives the account ID, but the share link must still be a version 2
	// account invite.
	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌ failed to generate the contact key:", err)
	}
	contactPub, err := crypto.MarshalPublicKey(key.GetPublic())
	if err != nil {
		t.Fatal("❌ failed to marshal the contact key:", err)
	}
	peerID, err := peer.IDFromPrivateKey(key)
	if err != nil {
		t.Fatal("❌ failed to derive the contact peer id:", err)
	}
	contactPeer := types.PeerID(peerID.String())
	contactGhost, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌ failed to derive the contact account id:", err)
	}
	if got := types.ShortID(contactPeer); got != contactGhost {
		t.Fatalf("❌ test setup: ShortID(node) = %q, want %q", got, contactGhost)
	}

	contacts := fakeContactSource{
		aliases:     map[types.GhostID]string{contactGhost: "Rutor"},
		accountPubs: map[types.GhostID][]byte{contactGhost: contactPub},
		peers:       map[types.GhostID]types.PeerID{contactGhost: contactPeer},
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share?id="+string(contactGhost), nil)
	rr := httptest.NewRecorder()
	Share(newPeerID(t), ownGhost, ownPub, contacts)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}

	invite, err := identity.ParseInviteLink(rr.Body.String())
	if err != nil {
		t.Fatal("❌ failed to parse the shared link:", err)
	}
	if invite.Version != 2 || invite.AccountID != contactGhost || invite.Node != contactPeer ||
		invite.Alias != "Rutor" || !bytes.Equal(invite.AccountPub, contactPub) {
		t.Fatalf("❌ invite = %+v, want account %q node %q", invite, contactGhost, contactPeer)
	}
}

func TestShareQR(t *testing.T) {
	t.Parallel()

	accountPub, ownGhost := newAccount(t)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share/qr", nil)
	rr := httptest.NewRecorder()
	ShareQR(newPeerID(t), ownGhost, accountPub, fakeContactSource{})(rr, req)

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
	Share(newPeerID(t), "AbCdEf12345", nil, fakeContactSource{})(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestShareQRUnknownContact(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share/qr?id=missing", nil)
	rr := httptest.NewRecorder()
	ShareQR(newPeerID(t), "AbCdEf12345", nil, fakeContactSource{})(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestShareWithoutNodePeer(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share", nil)
	rr := httptest.NewRecorder()
	Share("", "AbCdEf12345", nil, fakeContactSource{})(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusServiceUnavailable)
	}
}

func TestShareSavedAccountContactWithoutKey(t *testing.T) {
	t.Parallel()

	ownPub, ownGhost := newAccount(t)
	contactPeer := newPeerID(t)
	contactGhost := types.GhostID("ZzYyXx98765")
	contacts := fakeContactSource{
		aliases: map[types.GhostID]string{contactGhost: "Bobby"},
		peers:   map[types.GhostID]types.PeerID{contactGhost: contactPeer},
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/share?id="+string(contactGhost), nil)
	rr := httptest.NewRecorder()
	Share(newPeerID(t), ownGhost, ownPub, contacts)(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusInternalServerError, rr.Body.String())
	}
}
