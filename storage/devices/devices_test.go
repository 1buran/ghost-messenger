package devices

import (
	"testing"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func newTestDB(t *testing.T) *badger.DB {
	t.Helper()

	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestRepoSaveLoadDelete(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	cert := &protocol.GhostDeviceCert{
		Body: &protocol.GhostDevice{
			AccountId:  "account-1",
			DeviceName: "Pixel 7",
		},
		Sign: []byte("signature"),
	}

	if err := repo.Save("peer-1", cert); err != nil {
		t.Fatal("❌", err)
	}

	got, ok, err := repo.Load("peer-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok {
		t.Fatal("❌ Load() = false, want true")
	}
	if got.GetBody().GetAccountId() != cert.GetBody().GetAccountId() ||
		got.GetBody().GetDeviceName() != cert.GetBody().GetDeviceName() {
		t.Fatalf("❌ Load() = %+v, want %+v", got, cert)
	}

	if err := repo.Delete("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok, err := repo.Load("peer-1"); err != nil || ok {
		t.Fatalf("❌ Load() after Delete = (%v, %v), want (false, nil)", ok, err)
	}
}

func TestRepoList(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	for _, id := range []string{"peer-1", "peer-2"} {
		if err := repo.Save(types.PeerID(id), &protocol.GhostDeviceCert{
			Body: &protocol.GhostDevice{AccountId: "account-1", DeviceName: id},
		}); err != nil {
			t.Fatal("❌", err)
		}
	}

	var ids []string
	if err := repo.List(func(id types.PeerID, cert *protocol.GhostDeviceCert) bool {
		ids = append(ids, string(id)+":"+cert.GetBody().GetDeviceName())
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(ids) != 2 || ids[0] != "peer-1:peer-1" || ids[1] != "peer-2:peer-2" {
		t.Fatalf("❌ List() = %v", ids)
	}
	if err := repo.List(nil); err == nil {
		t.Fatal("❌ List(nil) succeeded, want error")
	}
}

func TestRepoRejectsEmptyID(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	if err := repo.Save("", &protocol.GhostDeviceCert{}); err == nil {
		t.Fatal("❌ Save with an empty peer id succeeded, want error")
	}
	if _, ok, err := repo.Load(""); err != nil || ok {
		t.Fatalf("❌ Load(empty) = (%v, %v), want (false, nil)", ok, err)
	}
}
