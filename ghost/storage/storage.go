package storage

import (
	"bytes"
	"errors"
	"path/filepath"

	"github.com/dgraph-io/badger/v4"
)

const (
	storageDir    = "badgerdb"
	peerKeyPrefix = "peer:"
	aliasSuffix   = ":alias"
	botSuffix     = ":bot"
)

type Storage struct {
	db *badger.DB
}

func (s Storage) Database() *badger.DB { return s.db }

// Creates a key of peer.
// The attr param expect in format prefixed with colon e.g. ":alias".
func (s Storage) Key(id, attr string) string {
	return peerKeyPrefix + id + attr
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
	if err := s.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix, suffix := []byte(peerKeyPrefix), []byte(aliasSuffix)
		preln, sufln := len(prefix), len(suffix)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			key := item.Key()

			if bytes.HasSuffix(key, suffix) {
				id := key[preln : len(key)-sufln]
				val, err := item.ValueCopy(nil)
				if err != nil {
					return err
				}
				data[string(id)] = string(val)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return data, nil
}

func (s Storage) MarkPeerAsBot(id string) error {
	return s.SaveData(s.Key(id, botSuffix), []byte("1"))
}

func (s Storage) IsPeerBot(id string) bool {
	if _, err := s.LoadData(s.Key(id, botSuffix)); errors.Is(err, badger.ErrKeyNotFound) {
		return false
	}
	return true
}

func (s Storage) GenerateAliasKey(peerID string) string { return s.Key(peerID, aliasSuffix) }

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
