package migrations

import (
	"bytes"
	"errors"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage"
)

type deviceKeyMove struct {
	from []byte
	to   []byte
}

// MigrateDeviceCertKeys moves certificates from the old flat device:<peer>
// namespace to device:certs:<peer>. New device:<kind>:<id> keys are skipped.
func MigrateDeviceCertKeys(store *storage.Storage) error {
	const oldPrefix = "device:"

	var moves []deviceKeyMove
	err := store.Database().View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix := []byte(oldPrefix)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			key := it.Item().KeyCopy(nil)
			suffix := key[len(prefix):]
			if len(suffix) == 0 || bytes.ContainsRune(suffix, ':') {
				continue
			}
			moves = append(moves, deviceKeyMove{
				from: key,
				to:   append([]byte("device:certs:"), suffix...),
			})
		}
		return nil
	})
	if err != nil {
		return err
	}

	return store.Database().Update(func(txn *badger.Txn) error {
		for _, move := range moves {
			item, err := txn.Get(move.from)
			if err != nil {
				if errors.Is(err, badger.ErrKeyNotFound) {
					continue
				}
				return err
			}
			value, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			if _, err := txn.Get(move.to); err == nil {
				// The new key is authoritative if both forms exist.
			} else if !errors.Is(err, badger.ErrKeyNotFound) {
				return err
			} else if err := txn.Set(move.to, value); err != nil {
				return err
			}
			if err := txn.Delete(move.from); err != nil {
				return err
			}
		}
		return nil
	})
}
