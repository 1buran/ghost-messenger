package state

import (
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

func TestContactAcksRegisterKeepsNewest(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	acks := NewContactAcks(store)
	accountID := types.GhostID("account-1")
	peerA := types.PeerID("peer-a")
	peerB := types.PeerID("peer-b")
	contactID := types.GhostID("contact-1")

	if got, err := acks.Load(accountID, peerA); err != nil || len(got) != 0 {
		t.Fatalf("❌ initial acks = (%v, %v), want empty", got, err)
	}
	if err := acks.Register(accountID, peerA, contactID, 20); err != nil {
		t.Fatal("❌", err)
	}
	if err := acks.Register(accountID, peerA, contactID, 10); err != nil {
		t.Fatal("❌", err)
	}
	got, err := acks.Load(accountID, peerA)
	if err != nil || got[contactID] != 20 {
		t.Fatalf("❌ acks = (%v, %v), want %s=20", got, err, contactID)
	}
	got, err = NewContactAcks(store).Load(accountID, peerA)
	if err != nil || got[contactID] != 20 {
		t.Fatalf("❌ persisted acks = (%v, %v), want %s=20", got, err, contactID)
	}
	if got, err := acks.Load(accountID, peerB); err != nil || len(got) != 0 {
		t.Fatalf("❌ other peer acks = (%v, %v), want empty", got, err)
	}
}
