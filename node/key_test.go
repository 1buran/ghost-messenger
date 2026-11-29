package node

import (
	"bytes"
	"errors"
	"testing"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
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

func TestLoadKeyReportsMissingKey(t *testing.T) {
	t.Parallel()

	store := testKeyStore{db: newTestDB(t)}
	key, err := LoadKey(store)
	if !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("❌ LoadKey error = %v, want %v", err, ErrKeyNotFound)
	}
	if key != nil {
		t.Fatal("❌ LoadKey returned a key for an empty store")
	}
}

func TestCreateKeyRefusesExistingKey(t *testing.T) {
	t.Parallel()

	store := testKeyStore{db: newTestDB(t)}
	if _, err := CreateKey(store); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := CreateKey(store); err == nil {
		t.Fatal("❌ CreateKey overwrote an existing key")
	}
}

func TestLoadKeyReportsCorruptData(t *testing.T) {
	t.Parallel()

	store := testKeyStore{db: newTestDB(t)}
	if err := dbutil.Save(store.db, keyName, []byte("not-a-key")); err != nil {
		t.Fatal("❌", err)
	}

	key, err := LoadKey(store)
	if err == nil {
		t.Fatal("❌ LoadKey accepted corrupt key data")
	}
	if errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("❌ LoadKey error = %v, want a corruption error", err)
	}
	if key != nil {
		t.Fatal("❌ LoadKey returned a key for corrupt data")
	}
}
