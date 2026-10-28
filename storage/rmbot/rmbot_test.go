package rmbot

import (
	"testing"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/types"
)

func newTestRepo(t *testing.T) *Repo {
	t.Helper()

	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return New(db)
}

func TestStageConfirmAndDelete(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := types.GhostID("ghost-1")

	if err := repo.Stage(id); err != nil {
		t.Fatal("❌", err)
	}
	state, ok, err := repo.State(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || state != sweeper.StatePending {
		t.Fatalf("❌ State = (%v, %v), want (pending, true)", state, ok)
	}

	// Staging an existing entry keeps its state.
	if err := repo.Stage(id); err != nil {
		t.Fatal("❌", err)
	}

	confirmed, err := repo.Confirm(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !confirmed {
		t.Fatal("❌ Confirm = false, want true")
	}
	state, ok, err = repo.State(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || state != sweeper.StateConfirmed {
		t.Fatalf("❌ State = (%v, %v), want (confirmed, true)", state, ok)
	}

	// Confirming an entry twice is idempotent.
	if confirmed, err = repo.Confirm(id); err != nil || !confirmed {
		t.Fatalf("❌ second Confirm = (%v, %v), want (true, nil)", confirmed, err)
	}

	var loaded []types.GhostID
	if err := repo.Load(func(id types.GhostID, _ sweeper.State) bool {
		loaded = append(loaded, id)
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(loaded) != 1 || loaded[0] != id {
		t.Fatalf("❌ Load = %v, want [%s]", loaded, id)
	}

	if err := repo.Delete(id); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok, err = repo.State(id); err != nil {
		t.Fatal("❌", err)
	}
	if ok {
		t.Fatal("❌ State = true after Delete, want false")
	}
}

func TestConfirmWithoutStage(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)

	confirmed, err := repo.Confirm("missing")
	if err != nil {
		t.Fatal("❌", err)
	}
	if confirmed {
		t.Fatal("❌ Confirm = true for a contact without a staged removal")
	}
}

func TestEmptyID(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)

	if err := repo.Stage(""); err == nil {
		t.Fatal("❌ Stage(empty) error = nil")
	}
	if _, err := repo.Confirm(""); err == nil {
		t.Fatal("❌ Confirm(empty) error = nil")
	}
	if _, _, err := repo.State(""); err == nil {
		t.Fatal("❌ State(empty) error = nil")
	}
	if err := repo.Delete(""); err == nil {
		t.Fatal("❌ Delete(empty) error = nil")
	}
}
