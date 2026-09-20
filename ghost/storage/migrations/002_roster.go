package migrations

import (
	"bytes"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/types"
)

func MigrateRosterUseInternalIDs(s *storage.Storage) (err error) {
	log := migrationLogger("MigrateRosterUseInternalIDs")

	return s.Database().Update(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix := []byte("peer:")
		aliasSuf := []byte(":alias")
		botSuf := []byte(":bot")
		nodeSuf := []byte(":node")

		preln, aliasln := len(prefix), len(aliasSuf)

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			key := item.Key()

			if !bytes.HasSuffix(key, aliasSuf) {
				continue
			}

			// 1. Get Peer ID, Alias and bot flag value
			peerID := key[preln : len(key)-aliasln]
			if len(peerID) == 11 {
				continue
			}

			alias, err := item.ValueCopy(nil)
			if err != nil {
				log.Warn("skip corrupted peer key", "key", string(key), "error", err)
				continue
			}

			var bot bool
			k := make([]byte, 0, len(prefix)+len(peerID)+len(botSuf))
			k = append(k, prefix...)
			k = append(k, peerID...)
			k = append(k, botSuf...)
			if _, err = txn.Get(k); err == nil {
				bot = true
			}

			// 2. Create new keys:
			id := []byte(s.GhostID(types.PeerID(peerID)))
			log.Debug("migrate peer", "peer_id", string(peerID), "ghost_id", string(id))

			if err := txn.Set(
				append(prefix, append(id, aliasSuf...)...), alias); err != nil {
				return err
			}
			if err := txn.Set(
				append(prefix, append(id, nodeSuf...)...), peerID); err != nil {
				return err
			}
			if bot {
				if err := txn.Set(
					append(prefix, append(id, botSuf...)...), []byte("1")); err != nil {
					return err
				}
			}

			// 3. Delete old keys:
			if err := txn.Delete(append(prefix, append(peerID, aliasSuf...)...)); err != nil {
				return err
			}
			if bot {
				if err := txn.Delete(append(prefix, append(peerID, botSuf...)...)); err != nil {
					return err
				}
			}

		}
		log.Info("✓ roster migrated to internal IDs")
		return nil
	})
}
