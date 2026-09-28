package rooms

import (
	"slices"
	"testing"

	"github.com/dgraph-io/badger/v4"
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

	if err := repo.Save("ghost-room-one"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Save("ghost-room-two"); err != nil {
		t.Fatal("❌", err)
	}

	got, err := repo.Load()
	if err != nil {
		t.Fatal("❌", err)
	}
	slices.Sort(got)
	want := []string{"ghost-room-one", "ghost-room-two"}
	if !slices.Equal(got, want) {
		t.Fatalf("❌ Load() = %v, want %v", got, want)
	}

	if err := repo.Delete("ghost-room-one"); err != nil {
		t.Fatal("❌", err)
	}

	got, err = repo.Load()
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 1 || got[0] != "ghost-room-two" {
		t.Fatalf("❌ Load() after Delete = %v, want [ghost-room-two]", got)
	}
}

func TestRepoLoadEmpty(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	got, err := repo.Load()
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 0 {
		t.Fatalf("❌ Load() = %v, want empty", got)
	}
}
