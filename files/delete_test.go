package files

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/transfer"
	"github.com/1buran/ghost-messenger/types"
)

func TestDeleteRemovesFileAndCursor(t *testing.T) {
	from := testPeer(t)
	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")

	store := newFakeStore()
	repo, dir := newRepo(t, store, fakeContacts{types.GhostID(from.String()): true})
	ft, err := repo.SaveFileTransfer(in)
	if err != nil {
		t.Fatalf("❌ failed to save file transfer: %v", err)
	}

	path := filepath.Join(dir, ft.ID)
	part := path + ".part"
	key := transfer.Key(from.String(), ft.ID, sum[:])
	writeTestFile(t, path)
	writeTestFile(t, part)
	if err := repo.Save(key, 42); err != nil {
		t.Fatalf("❌ failed to save cursor: %v", err)
	}

	if err := repo.Delete(ft.ID); err != nil {
		t.Fatalf("❌ failed to delete file transfer: %v", err)
	}
	requireGone(t, path)
	requireGone(t, part)
	if _, ok, err := repo.Load(key); err != nil || ok {
		t.Fatalf("❌ cursor still exists: ok %v, err %v", ok, err)
	}
}

func TestDeletePeerRemovesOnlyThePeerFiles(t *testing.T) {
	peer := testPeer(t)
	other := testPeer(t)
	firstSum := sha256.Sum256([]byte("first"))
	secondSum := sha256.Sum256([]byte("second"))
	foreignSum := sha256.Sum256([]byte("foreign"))

	store := newFakeStore()
	contacts := fakeContacts{
		types.GhostID(peer.String()):  true,
		types.GhostID(other.String()): true,
	}
	repo, dir := newRepo(t, store, contacts)

	first := mustSave(t, repo, testIncoming(t, peer, "first.bin", 1, firstSum[:], ""))
	second := mustSave(t, repo, testIncoming(t, peer, "second.bin", 1, secondSum[:], ""))
	foreign := mustSave(t, repo, testIncoming(t, other, "foreign.bin", 1, foreignSum[:], ""))

	firstKey := transfer.Key(peer.String(), first.ID, firstSum[:])
	secondKey := transfer.Key(peer.String(), second.ID, secondSum[:])
	foreignKey := transfer.Key(other.String(), foreign.ID, foreignSum[:])
	writeTestFile(t, filepath.Join(dir, first.ID))
	writeTestFile(t, filepath.Join(dir, second.ID))
	writeTestFile(t, filepath.Join(dir, foreign.ID))
	if err := repo.Save(firstKey, 1); err != nil {
		t.Fatalf("❌ failed to save first cursor: %v", err)
	}
	if err := repo.Save(secondKey, 2); err != nil {
		t.Fatalf("❌ failed to save second cursor: %v", err)
	}
	if err := repo.Save(foreignKey, 3); err != nil {
		t.Fatalf("❌ failed to save foreign cursor: %v", err)
	}

	if err := repo.DeletePeer(types.GhostID(peer.String())); err != nil {
		t.Fatalf("❌ failed to delete peer files: %v", err)
	}
	requireGone(t, filepath.Join(dir, first.ID))
	requireGone(t, filepath.Join(dir, second.ID))
	requireFile(t, filepath.Join(dir, foreign.ID))
	if _, ok, err := repo.Load(firstKey); err != nil || ok {
		t.Fatalf("❌ peer cursor still exists: ok %v, err %v", ok, err)
	}
	if off, ok, err := repo.Load(foreignKey); err != nil || !ok || off != 3 {
		t.Fatalf("❌ foreign cursor = (%d, %v, %v), want (3, true, nil)", off, ok, err)
	}
}

func TestDeleteMissingFileTransfer(t *testing.T) {
	repo, _ := newRepo(t, newFakeStore(), fakeContacts{})
	if err := repo.Delete(uuid.NewString()); err != nil {
		t.Fatalf("❌ delete missing file transfer: %v", err)
	}
}

func mustSave(t *testing.T, repo *Repo, in *protocol.Incoming) FileTransfer {
	t.Helper()

	ft, err := repo.SaveFileTransfer(in)
	if err != nil {
		t.Fatalf("❌ failed to save file transfer: %v", err)
	}
	return ft
}

func writeTestFile(t *testing.T, path string) {
	t.Helper()

	if err := os.WriteFile(path, []byte("test"), 0o600); err != nil {
		t.Fatalf("❌ failed to write test file: %v", err)
	}
}

func requireGone(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("❌ %s still exists, stat error: %v", path, err)
	}
}

func requireFile(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("❌ %s must exist: %v", path, err)
	}
}
