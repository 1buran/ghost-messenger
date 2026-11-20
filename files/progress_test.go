package files

import (
	"testing"

	"github.com/1buran/ghost-messenger/transfer"
)

func TestProgress(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{})

	if err := repo.Save(transfer.Key("peer-1", "file-1", nil), 42); err != nil {
		t.Fatalf("❌ failed to save cursor: %v", err)
	}
	if got := repo.Progress("peer-1", "file-1", nil); got != 42 {
		t.Fatalf("❌ progress = %d, want 42", got)
	}
	if got := repo.Progress("peer-1", "missing", nil); got != 0 {
		t.Fatalf("❌ missing progress = %d, want 0", got)
	}
}
