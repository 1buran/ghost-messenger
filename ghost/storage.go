package ghost

import (
	"path/filepath"

	"github.com/dgraph-io/badger/v4"
)

var db *badger.DB

const (
	storageDir = "badgerdb"
)

func InitStore(basePath string) (err error) {
	opts := badger.DefaultOptions(filepath.Join(basePath, storageDir)).
		WithLogger(nil) // disable flood of log messages
	opts.IndexCacheSize = 10 << 20 // 10 MB
	db, err = badger.Open(opts)
	return
}

func SaveData(key string, val []byte) error {
	return db.Update(func(txn *badger.Txn) error {
		return txn.Set([]byte(key), val)
	})
}

func LoadData(key string) ([]byte, error) {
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

func StorageAliasKey(peerID string) string { return "peer:" + peerID }
