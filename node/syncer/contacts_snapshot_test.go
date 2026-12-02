package syncer

import (
	"crypto/rand"
	"errors"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

func TestIssueAndVerifyContactsSnapshot(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	record := newContactRecord(t, "Bob", []string{"work"})
	snapshot, err := IssueContactsSnapshot(accountKey, accountID, []contacts.Record{record}, 7)
	if err != nil {
		t.Fatal("❌", err)
	}
	if snapshot.GetAccountId() != string(accountID) || snapshot.GetVersion() != 7 {
		t.Fatalf("❌ snapshot = %+v", snapshot)
	}
	if !domain.IsUUID(snapshot.GetId()) {
		t.Fatalf("❌ snapshot id = %q, want a UUID", snapshot.GetId())
	}
	if len(snapshot.GetSign()) == 0 {
		t.Fatal("❌ snapshot is not signed")
	}

	got, err := VerifyContactsSnapshot(snapshot, accountKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 1 {
		t.Fatalf("❌ verified records = %d, want 1", len(got))
	}
	if got[0].ID != record.ID || got[0].Node != record.Node || got[0].Alias != record.Alias {
		t.Fatalf("❌ verified record = %+v, want %+v", got[0], record)
	}
	if len(got[0].AccountPub) == 0 || len(got[0].Tags) != 1 || got[0].Tags[0] != "work" {
		t.Fatalf("❌ verified record fields = %+v", got[0])
	}
}

func TestVerifyContactsSnapshotRejectsTampering(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	snapshot, err := IssueContactsSnapshot(
		accountKey,
		accountID,
		[]contacts.Record{newContactRecord(t, "Bob", nil)},
		1,
	)
	if err != nil {
		t.Fatal("❌", err)
	}

	snapshot.Contacts[0].Alias = "Mallory"
	if _, err := VerifyContactsSnapshot(snapshot, accountKey.GetPublic()); !errors.Is(err, ErrContactsSnapshot) {
		t.Fatalf("❌ VerifyContactsSnapshot() error = %v, want %v", err, ErrContactsSnapshot)
	}

	snapshot, err = IssueContactsSnapshot(
		accountKey,
		accountID,
		[]contacts.Record{newContactRecord(t, "Bob", nil)},
		1,
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	snapshot.Id = ""
	if _, err := VerifyContactsSnapshot(snapshot, accountKey.GetPublic()); !errors.Is(err, ErrContactsSnapshot) {
		t.Fatalf("❌ VerifyContactsSnapshot(empty id) error = %v, want %v", err, ErrContactsSnapshot)
	}

	snapshot, err = IssueContactsSnapshot(
		accountKey,
		accountID,
		[]contacts.Record{newContactRecord(t, "Bob", nil)},
		1,
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	otherKey, _ := newAccount(t)
	if _, err := VerifyContactsSnapshot(snapshot, otherKey.GetPublic()); !errors.Is(err, ErrContactsSnapshot) {
		t.Fatalf("❌ VerifyContactsSnapshot(other account) error = %v, want %v", err, ErrContactsSnapshot)
	}
}

func TestIssueContactsSnapshotRejectsMismatchedContactKey(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	record := newContactRecord(t, "Bob", nil)
	otherKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	otherPub, err := crypto.MarshalPublicKey(otherKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	record.AccountPub = otherPub

	if _, err := IssueContactsSnapshot(accountKey, accountID, []contacts.Record{record}, 1); err == nil {
		t.Fatal("❌ IssueContactsSnapshot accepted a contact key that does not match the contact ID")
	}
}

func TestIssueContactsSnapshotSortsContacts(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	first := newContactRecord(t, "Alice", nil)
	second := newContactRecord(t, "Bob", nil)
	if first.ID < second.ID {
		first, second = second, first
	}
	snapshot, err := IssueContactsSnapshot(accountKey, accountID, []contacts.Record{first, second}, 1)
	if err != nil {
		t.Fatal("❌", err)
	}
	if snapshot.GetContacts()[0].GetId() > snapshot.GetContacts()[1].GetId() {
		t.Fatalf("❌ contacts are not sorted: %q, %q",
			snapshot.GetContacts()[0].GetId(), snapshot.GetContacts()[1].GetId())
	}
}

func newAccount(t *testing.T) (crypto.PrivKey, types.GhostID) {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	id, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	return key, id
}

func newContactRecord(t *testing.T, alias string, tags []string) contacts.Record {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	id, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	node, err := identity.DevicePeerID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	pub, err := crypto.MarshalPublicKey(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	return contacts.Record{
		ID:         id,
		Alias:      alias,
		Node:       node,
		AccountPub: pub,
		Tags:       tags,
	}
}
