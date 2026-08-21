package migrations

import (
	"log"
	"os"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/types"
)

func MigrateBotSpecUseInternalIDs(s *storage.Storage) (err error) {
	logger := log.New(os.Stdout,
		"⟨GHOST/MIGRATIONS⟩ MigrateNotSpecUseInternalIDs ",
		log.Default().Flags()|log.Lmsgprefix)

	return s.Database().Update(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix := []byte("spec:")
		preln := len(prefix)

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			key := item.Key()

			// 1. Get Peer ID
			peerID := key[preln:]
			if len(peerID) == 11 {
				continue
			}

			spec, err := item.ValueCopy(nil)
			if err != nil {
				logger.Printf("skip corrupted spec key %s: %s", string(key), err)
				continue
			}

			// 2. Create new keys:
			id := []byte(s.GhostID(types.PeerID(peerID)))
			logger.Printf("migrate peer: %s -> %s", peerID, id)

			if err := txn.Set(append(prefix, id...), spec); err != nil {
				return err
			}

			// 3. Delete old keys:
			if err := txn.Delete(key); err != nil {
				return err
			}
		}
		logger.Println("✓ successfully migrated bot specs to internal IDs")
		return nil
	})
}
