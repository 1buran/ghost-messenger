package storage

import (
	"path/filepath"

	"github.com/dgraph-io/badger/v4"
)

const (
	storageDir = "badgerdb"
)

type Storage struct {
	db *badger.DB
}

func (s Storage) SaveData(key string, val []byte) error {
	return s.db.Update(func(txn *badger.Txn) error {
		return txn.Set([]byte(key), val)
	})
}

func (s Storage) LoadData(key string) ([]byte, error) {
	var val []byte
	err := s.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get([]byte(key))
		if err != nil {
			return err
		}
		val, err = item.ValueCopy(nil)
		return err
	})
	return val, err
}

func InitStore(basePath string) (*Storage, error) {
	opts := badger.DefaultOptions(filepath.Join(basePath, storageDir)).
		WithLogger(nil) // disable flood of log messages
	opts.IndexCacheSize = 10 << 20 // 10 MB
	db, err := badger.Open(opts)
	if err != nil {
		return nil, err
	}
	return &Storage{db: db}, nil
}

func StorageAliasKey(peerID string) string { return "peer:" + peerID }
