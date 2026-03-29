package storage

import (
	"path/filepath"

	"github.com/dgraph-io/badger/v4"
)

const (
	storageDir    = "badgerdb"
	peerKeyPrefix = "peer:"
)

type Storage struct {
	db *badger.DB
}

func (s Storage) SaveData(key string, val []byte) error {
	return s.db.Update(func(txn *badger.Txn) error {
		return txn.Set([]byte(key), val)
	})
}

func (s Storage) DeleteData(key string) error {
	return s.db.Update(func(txn *badger.Txn) error {
		return txn.Delete([]byte(key))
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

func (s Storage) LoadPeerAliases() (map[string]string, error) {
	data := make(map[string]string)
	prefixLen := len(peerKeyPrefix)
	if err := s.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		it := txn.NewIterator(opts)
		defer it.Close()

		prefix := []byte(peerKeyPrefix)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			id := string(item.Key())[prefixLen:]
			val, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			alias := string(val)
			data[id] = alias
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return data, nil
}

func (s Storage) GenerateAliasKey(peerID string) string { return peerKeyPrefix + peerID }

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
