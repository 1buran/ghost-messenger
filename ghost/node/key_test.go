package node

import (
	"bytes"
	"testing"

	"github.com/dgraph-io/badger/v4"
)

type testKeyStore struct {
	db *badger.DB
}

func (s testKeyStore) Database() *badger.DB { return s.db }

func newTestDB(t *testing.T) *badger.DB {
	t.Helper()

	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestLoadOrCreateKeyGeneratesAndReuses(t *testing.T) {
	t.Parallel()

	store := testKeyStore{db: newTestDB(t)}

	first, err := LoadOrCreateKey(store)
	if err != nil {
		t.Fatal("❌", err)
	}
	if first == nil {
		t.Fatal("❌ LoadOrCreateKey returned a nil key")
	}

	rawFirst, err := first.Raw()
	if err != nil {
		t.Fatal("❌", err)
	}

	second, err := LoadOrCreateKey(store)
	if err != nil {
		t.Fatal("❌", err)
	}
	rawSecond, err := second.Raw()
	if err != nil {
		t.Fatal("❌", err)
	}

	if !bytes.Equal(rawFirst, rawSecond) {
		t.Fatal("❌ LoadOrCreateKey generated different keys, want the saved key to be reused")
	}
}
