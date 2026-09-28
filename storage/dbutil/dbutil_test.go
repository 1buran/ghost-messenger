package dbutil

import (
	"testing"
	"time"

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

func TestSaveAndLoadRoundTrip(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)

	if err := Save(db, "key", []byte("value")); err != nil {
		t.Fatal("❌", err)
	}

	got, err := Load(db, "key")
	if err != nil {
		t.Fatal("❌", err)
	}
	if string(got) != "value" {
		t.Fatalf("❌ Load(key) = %q, want value", got)
	}
}

func TestLoadMissingKey(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)

	if _, err := Load(db, "missing"); err == nil {
		t.Fatal("❌ Load(missing) succeeded, want error")
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)

	if err := Save(db, "key", []byte("value")); err != nil {
		t.Fatal("❌", err)
	}
	if err := Delete(db, "key"); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := Load(db, "key"); err == nil {
		t.Fatal("❌ Load(key) succeeded after Delete, want error")
	}
}

func TestDeleteAllByPrefix(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)

	for _, key := range []string{"a:1", "a:2", "b:1"} {
		if err := Save(db, key, []byte("1")); err != nil {
			t.Fatal("❌", err)
		}
	}

	if err := DeleteAll(db, []byte("a:")); err != nil {
		t.Fatal("❌", err)
	}

	for _, key := range []string{"a:1", "a:2"} {
		if _, err := Load(db, key); err == nil {
			t.Fatalf("❌ Load(%q) succeeded after DeleteAll, want error", key)
		}
	}
	if _, err := Load(db, "b:1"); err != nil {
		t.Fatalf("❌ Load(b:1) error = %v, want success", err)
	}
}

func TestScanIteratesPrefixAndStops(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)

	for _, key := range []string{"p:1", "p:2", "p:3", "q:1"} {
		if err := Save(db, key, []byte("1")); err != nil {
			t.Fatal("❌", err)
		}
	}

	var got []string
	err := Scan(db, []byte("p:"), func(key []byte) bool {
		got = append(got, string(key))
		return len(got) < 2 // stop after the second key
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	if len(got) != 2 {
		t.Fatalf("❌ Scan collected %d keys, want 2", len(got))
	}
	if got[0] != "p:1" || got[1] != "p:2" {
		t.Fatalf("❌ Scan keys = %v, want [p:1 p:2]", got)
	}
}

func TestSaveWithTTL(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)

	if err := SaveWithTTL(db, "ttl-key", []byte("value"), time.Minute); err != nil {
		t.Fatal("❌", err)
	}

	got, err := Load(db, "ttl-key")
	if err != nil {
		t.Fatal("❌", err)
	}
	if string(got) != "value" {
		t.Fatalf("❌ Load(ttl-key) = %q, want value", got)
	}
}
