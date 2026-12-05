package runtime

import (
	"bytes"
	"testing"
	"time"

	"github.com/dgraph-io/badger/v4"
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

func TestSaveLoadAndPrefixes(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	key := "sweeper:rmbot:ghost-1:start"

	if _, ok, err := repo.Load(key); err != nil {
		t.Fatal("❌", err)
	} else if ok {
		t.Fatal("❌ Load reported a missing key")
	}

	if err := repo.Save(key, []byte("123")); err != nil {
		t.Fatal("❌", err)
	}
	value, ok, err := repo.Load(key)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || !bytes.Equal(value, []byte("123")) {
		t.Fatalf("❌ Load = (%q, %v), want (123, true)", value, ok)
	}

	if has, err := repo.HasPrefix("sweeper:rmbot:"); err != nil || !has {
		t.Fatalf("❌ HasPrefix = (%v, %v), want (true, nil)", has, err)
	}
	if has, err := repo.HasPrefix("other:"); err != nil || has {
		t.Fatalf("❌ HasPrefix = (%v, %v), want (false, nil)", has, err)
	}

	var keys [][]byte
	if err := repo.Scan("sweeper:rmbot:", func(key, _ []byte) bool {
		keys = append(keys, append([]byte(nil), key...))
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(keys) != 1 || !bytes.Equal(keys[0], []byte(key)) {
		t.Fatalf("❌ Scan keys = %q, want [%s]", keys, key)
	}

	if err := repo.DeletePrefix("sweeper:rmbot:ghost-1:"); err != nil {
		t.Fatal("❌", err)
	}
	if has, err := repo.HasPrefix("sweeper:rmbot:"); err != nil || has {
		t.Fatalf("❌ HasPrefix = (%v, %v), want (false, nil) after DeletePrefix", has, err)
	}
}

func TestUpdate(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	key := "sweeper:update"

	err := repo.Update(key, func(old []byte, found bool) ([]byte, bool, error) {
		if found || len(old) != 0 {
			t.Fatalf("❌ initial Update = (%q, %v), want missing", old, found)
		}
		return []byte("1"), true, nil
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	err = repo.Update(key, func(old []byte, found bool) ([]byte, bool, error) {
		if !found || !bytes.Equal(old, []byte("1")) {
			t.Fatalf("❌ Update old = (%q, %v), want (1, true)", old, found)
		}
		return []byte("2"), false, nil
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	value, found, err := repo.Load(key)
	if err != nil || !found || !bytes.Equal(value, []byte("1")) {
		t.Fatalf("❌ Load after skipped Update = (%q, %v, %v), want (1, true, nil)", value, found, err)
	}
}

func TestDeleteEmptyPrefix(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)

	if err := repo.DeletePrefix(""); err == nil {
		t.Fatal("❌ DeletePrefix(empty) error = nil")
	}
}

func TestAcquireAndDelete(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	key := "sweeper:lock"

	ok, err := repo.Acquire(key, time.Minute)
	if err != nil || !ok {
		t.Fatalf("❌ Acquire = (%v, %v), want (true, nil)", ok, err)
	}
	ok, err = repo.Acquire(key, time.Minute)
	if err != nil || ok {
		t.Fatalf("❌ second Acquire = (%v, %v), want (false, nil)", ok, err)
	}

	if err := repo.Delete(key); err != nil {
		t.Fatal("❌", err)
	}
	ok, err = repo.Acquire(key, time.Minute)
	if err != nil || !ok {
		t.Fatalf("❌ Acquire after Delete = (%v, %v), want (true, nil)", ok, err)
	}
}
