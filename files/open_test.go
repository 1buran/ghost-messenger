package files

import (
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

func TestReadyAndOpen(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	repo, dir := newRepo(t, store, fakeContacts{types.GhostID(from.String()): true})

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "film.mkv", uint64(len("payload")), sum[:], "")
	ft, err := repo.SaveFileTransfer(in)
	if err != nil {
		t.Fatalf("❌ failed to save file transfer: %v", err)
	}

	if repo.Ready(ft.ID) {
		t.Fatal("❌ transfer is ready before the final file is stored")
	}
	if _, _, err := repo.Open(ft.ID); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("❌ open before ready = %v, want fs.ErrNotExist", err)
	}

	if err := os.WriteFile(filepath.Join(dir, ft.ID), []byte("payload"), 0o600); err != nil {
		t.Fatalf("❌ failed to write final file: %v", err)
	}
	if !repo.Ready(ft.ID) {
		t.Fatal("❌ stored final file is not ready")
	}

	opened, f, err := repo.Open(ft.ID)
	if err != nil {
		t.Fatalf("❌ failed to open final file: %v", err)
	}
	defer func() { _ = f.Close() }()

	if opened.Name != "film.mkv" {
		t.Fatalf("❌ name = %q, want film.mkv", opened.Name)
	}
	if opened.MIME != "application/octet-stream" {
		t.Fatalf("❌ mime = %q, want application/octet-stream", opened.MIME)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("❌ failed to read final file: %v", err)
	}
	if string(data) != "payload" {
		t.Fatalf("❌ content = %q, want payload", data)
	}
}

func TestReadyRejectsInvalidID(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{types.GhostID(from.String()): true})

	if repo.Ready("../file") {
		t.Fatal("❌ invalid file id is ready")
	}
}
