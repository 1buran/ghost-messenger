package migrations

import (
	"bytes"
	"log"
	"os"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/storage"
)

func MigrateRosterAliasesToSubkey(s *storage.Storage) (err error) {
	logger := log.New(os.Stdout,
		"⟨GHOST/MIGRATIONS⟩ MigrateRosterAliasesToSubkey ",
		log.Default().Flags()|log.Lmsgprefix)
	return s.Database().Update(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix := []byte("peer:")
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			key := item.Key()

			// old format: peer:{ID} - {aliasVal}
			// new format: peer:{ID}:alias - {Val}
			if bytes.Count(key, []byte(":")) == 1 {
				val, err := item.ValueCopy(nil)
				if err != nil {
					return err
				}
				newKey := append(key, []byte(":alias")...)
				logger.Printf("convert %q -> %q", key, newKey)
				if err := txn.Set(newKey, val); err != nil {
					return err
				}
				if err := txn.Delete(key); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
