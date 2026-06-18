package dbutil

import (
	"time"

	"github.com/dgraph-io/badger/v4"
)

func Save(db *badger.DB, key string, val []byte) error {
	return db.Update(func(txn *badger.Txn) error {
		return txn.Set([]byte(key), val)
	})
}

func SaveWithTTL(db *badger.DB, key string, val []byte, ttl time.Duration) error {
	return db.Update(func(txn *badger.Txn) error {
		return txn.SetEntry(badger.NewEntry([]byte(key), val).WithTTL(ttl))
	})
}

func Delete(db *badger.DB, key string) error {
	return db.Update(func(txn *badger.Txn) error {
		return txn.Delete([]byte(key))
	})
}

func DeleteAll(db *badger.DB, prefix []byte) error {
	return db.DropPrefix(prefix)
}

func Load(db *badger.DB, key string) ([]byte, error) {
	var val []byte
	err := db.View(func(txn *badger.Txn) error {
		item, err := txn.Get([]byte(key))
		if err != nil {
			return err
		}
		val, err = item.ValueCopy(nil)
		return err
	})
	return val, err
}

func Scan(db *badger.DB, prefix []byte, handle func(key []byte) bool) error {
	return db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			k := item.Key()
			if !handle(k) {
				break
			}
		}
		return nil
	})
}
