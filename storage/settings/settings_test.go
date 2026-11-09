package settings

import (
	"slices"
	"testing"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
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

func TestQuickReactionCodesRoundTrip(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	want := []string{"a", "b", "c"}

	if err := repo.SaveQuickReactionCodes(want); err != nil {
		t.Fatal("❌", err)
	}
	got, ok, err := repo.LoadQuickReactionCodes()
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok {
		t.Fatal("❌ LoadQuickReactionCodes reported a missing key")
	}
	if !slices.Equal(got, want) {
		t.Fatalf("❌ LoadQuickReactionCodes = %v, want %v", got, want)
	}
}

func TestQuickReactionCodesMissing(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	codes, ok, err := repo.LoadQuickReactionCodes()
	if err != nil {
		t.Fatal("❌", err)
	}
	if ok || codes != nil {
		t.Fatalf("❌ LoadQuickReactionCodes = (%v, %v), want (nil, false)", codes, ok)
	}
}

func TestQuickReactionCodesCorrupted(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)
	if err := dbutil.Save(db, quickReactionsKey, []byte("{")); err != nil {
		t.Fatal("❌", err)
	}

	if _, ok, err := New(db).LoadQuickReactionCodes(); err == nil || ok {
		t.Fatalf("❌ LoadQuickReactionCodes() = (%v, %v), want an error", ok, err)
	}
}
