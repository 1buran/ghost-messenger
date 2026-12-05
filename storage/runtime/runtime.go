// Package runtime stores runtime metadata of background services under the
// runtime: prefix. It is deliberately a plain key-value dump: every service
// owns the layout and meaning of its keys.
package runtime

import (
	"bytes"
	"errors"
	"time"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
)

const keyPrefix = "runtime:"

// Repo stores runtime metadata in BadgerDB.
type Repo struct {
	db *badger.DB
}

// New returns a Repo backed by db.
func New(db *badger.DB) *Repo {
	return &Repo{db: db}
}

// Save stores value under key.
func (r Repo) Save(key string, value []byte) error {
	return dbutil.Save(r.db, keyPrefix+key, value)
}

// Load returns the value stored under key and whether the key exists.
func (r Repo) Load(key string) ([]byte, bool, error) {
	value, err := dbutil.Load(r.db, keyPrefix+key)
	if errors.Is(err, badger.ErrKeyNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return value, true, nil
}

// Update atomically loads key, calls fn and stores the returned value when
// write is true. fn runs inside the write transaction and must not call this
// repository again.
func (r Repo) Update(
	key string,
	fn func(old []byte, found bool) (next []byte, write bool, err error),
) error {
	fullKey := []byte(keyPrefix + key)
	return r.db.Update(func(txn *badger.Txn) error {
		var old []byte
		found := false
		item, err := txn.Get(fullKey)
		if err == nil {
			old, err = item.ValueCopy(nil)
			if err != nil {
				return err
			}
			found = true
		} else if !errors.Is(err, badger.ErrKeyNotFound) {
			return err
		}

		next, write, err := fn(old, found)
		if err != nil || !write {
			return err
		}
		return txn.Set(fullKey, next)
	})
}

// Acquire sets key with ttl unless it already exists. It reports whether the
// key was acquired.
func (r Repo) Acquire(key string, ttl time.Duration) (bool, error) {
	acquired := false
	err := r.db.Update(func(txn *badger.Txn) error {
		_, err := txn.Get([]byte(keyPrefix + key))
		if err == nil {
			// The key exists: the lock is taken. Commit the no-op
			// transaction and report false below.
			return nil
		}
		if !errors.Is(err, badger.ErrKeyNotFound) {
			return err
		}

		entry := badger.NewEntry([]byte(keyPrefix+key), []byte{1}).WithTTL(ttl)
		if err := txn.SetEntry(entry); err != nil {
			return err
		}
		acquired = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return acquired, nil
}

// Delete removes key.
func (r Repo) Delete(key string) error {
	return dbutil.Delete(r.db, keyPrefix+key)
}

// DeletePrefix removes every key under prefix.
func (r Repo) DeletePrefix(prefix string) error {
	if prefix == "" {
		return errors.New("prefix is empty")
	}
	return dbutil.DeleteAll(r.db, []byte(keyPrefix+prefix))
}

// HasPrefix reports whether at least one key exists under prefix.
func (r Repo) HasPrefix(prefix string) (bool, error) {
	found := false
	err := dbutil.Scan(r.db, []byte(keyPrefix+prefix), func([]byte) bool {
		found = true
		return false
	})
	return found, err
}

// Scan iterates over the keys under prefix and passes them without the
// runtime: prefix. The callback must not retain key or value after it returns.
func (r Repo) Scan(prefix string, fn func(key, value []byte) bool) error {
	full := []byte(keyPrefix + prefix)

	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(full); it.ValidForPrefix(full); it.Next() {
			item := it.Item()
			value, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			key := bytes.TrimPrefix(item.Key(), []byte(keyPrefix))
			if !fn(key, value) {
				break
			}
		}
		return nil
	})
}
