package storage

import (
	"bytes"
	"errors"
	"path/filepath"
	"time"

	"github.com/dgraph-io/badger/v4"
)

const (
	storageDir     = "badgerdb"
	peerKeyPrefix  = "peer:"
	roomsKeyPrefix = "rooms:"
	specKeyPrefix  = "spec:"
	aliasSuffix    = ":alias"
	botSuffix      = ":bot"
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

func (s Storage) SaveDataWithTTL(key string, val []byte, ttl time.Duration) error {
	return s.db.Update(func(txn *badger.Txn) error {
		return txn.SetEntry(badger.NewEntry([]byte(key), val).WithTTL(ttl))
	})
}

func (s Storage) DeleteData(key string) error {
	return s.db.Update(func(txn *badger.Txn) error {
		return txn.Delete([]byte(key))
	})
}

func (s Storage) DeleteAll(prefix []byte) error {
	return s.db.DropPrefix(prefix)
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

// LoadPeers loads peers from db.
// For every peer found it invokes function fn and pass the peer data inside.
func (s Storage) LoadPeers(fn func(id, alias string, bot bool)) error {
	return s.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix, aliasSuf := []byte(peerKeyPrefix), []byte(aliasSuffix)
		preln, aliasln := len(prefix), len(aliasSuf)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			key := item.Key()

			if !bytes.HasSuffix(key, aliasSuf) {
				continue
			}

			id := string(key[preln : len(key)-aliasln])
			val, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			alias := string(val)

			var bot bool
			if _, err = txn.Get([]byte(s.Key(id, botSuffix))); err == nil {
				bot = true
			}

			fn(id, alias, bot)
		}
		return nil
	})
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

func (s Storage) GenerateBotKey(peerID string) string   { return s.Key(peerID, botSuffix) }
func (s Storage) GenerateAliasKey(peerID string) string { return s.Key(peerID, aliasSuffix) }

// TrackEvent tracks event in db by given key prefix.
// Expected format of prefix: tag plus colon e.g. "event:".
func (s Storage) TrackEvent(prefix, tag string, data []byte) (id string, err error) {
	id = NewEventID(prefix, tag)
	err = s.SaveData(id, data)
	return
}

func (s Storage) TrackEventWithTTL(prefix, tag string, data []byte, ttl time.Duration) (id string, err error) {
	id = NewEventID(prefix, tag)
	err = s.SaveDataWithTTL(id, data, ttl)
	return
}

// IterEvents iterated over tracked events.
// Expected input format:
// - prefix: key prefix for scan, ends with colon e.g. "news:html:"
// - tag: tag or topic name, ends with colon e.g. "topic:"
// - afterID: unix timestamp in nanoseconds + random bytes e.g. "1775828208523200981-f2f1"
func (s Storage) IterEvents(prefix, tag, afterID []byte, fn func(id, data []byte) bool) error {
	return s.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix = append(prefix, tag...) // news:html:topic:
		after := ExtractTsFromEventID(afterID)
		offset := append(prefix, after...) // news:html:topic:1775828208523200981
		prefln := len(prefix)

		for it.Seek(offset); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			id := item.Key()[prefln:]

			if bytes.Equal(id, afterID) { // ignore first already fetched
				continue
			}

			val, _ := item.ValueCopy(nil)
			if !fn(id, val) {
				break
			}
		}
		return nil
	})
}

func (s Storage) Scan(prefix []byte, handle func(key []byte) bool) error {
	return s.db.View(func(txn *badger.Txn) error {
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

func (s Storage) SaveRoom(room string) error {
	return s.SaveData(roomsKeyPrefix+room, []byte("1"))
}

func (s Storage) DeleteRoom(room string) error {
	return s.DeleteData(roomsKeyPrefix + room)
}

func (s Storage) LoadRooms() (rooms []string, err error) {
	prefix := []byte(roomsKeyPrefix)
	preln := len(prefix)
	if err := s.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			rooms = append(rooms, string(it.Item().Key()[preln:]))
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return
}

func (s Storage) UpdateSpec(id string, data []byte) error {
	key := specKeyPrefix + id
	return s.SaveData(key, data)
}

func (s Storage) LoadSpec(id string) ([]byte, error) {
	key := specKeyPrefix + id
	return s.LoadData(key)
}

func (s Storage) DeleteSpec(id string) error {
	key := specKeyPrefix + id
	return s.DeleteData(key)
}

func InitStore(basePath string) (*Storage, error) {
	opts := badger.DefaultOptions(filepath.Join(basePath, storageDir)).
		WithLogger(nil) // disable flood of log messages

	opts.BlockCacheSize = 16 << 20
	opts.IndexCacheSize = 8 << 20
	opts.MemTableSize = 8 << 20
	opts.NumMemtables = 2
	opts.ValueLogFileSize = 16 << 20
	opts.CompactL0OnClose = true

	db, err := badger.Open(opts)
	if err != nil {
		return nil, err
	}
	return &Storage{db: db}, nil
}
