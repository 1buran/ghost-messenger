package specs

import (
	"bytes"
	"testing"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/types"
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

func TestRepoUpdateLoadDelete(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	if err := repo.Update("ghost-1", []byte("spec")); err != nil {
		t.Fatal("❌", err)
	}

	got, err := repo.Load("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(got, []byte("spec")) {
		t.Fatalf("❌ Load(ghost-1) = %q, want spec", got)
	}

	if err := repo.Delete("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := repo.Load("ghost-1"); err == nil {
		t.Fatal("❌ Load(ghost-1) succeeded after Delete, want error")
	}
}

func TestRepoKey(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	if got := repo.Key("ghost-1"); got != "spec:ghost-1" {
		t.Fatalf("❌ Key(ghost-1) = %q, want spec:ghost-1", got)
	}
	if repo.Key(types.GhostID("")) != "spec:" {
		t.Fatal("❌ Key(empty) should keep the prefix")
	}
}
