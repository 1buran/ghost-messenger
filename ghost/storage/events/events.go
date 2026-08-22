package events

import (
	"bytes"
	"time"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
)

type Repo struct {
	db *badger.DB
}

func New(db *badger.DB) *Repo { return &Repo{db: db} }

// Track saves an event under a new event ID built from prefix and tag.
func (r Repo) Track(prefix, tag string, data []byte) (id string, err error) {
	id = NewEventID(prefix, tag)
	err = dbutil.Save(r.db, id, data)
	return
}

func (r Repo) TrackWithTTL(prefix, tag string, data []byte, ttl time.Duration) (id string, err error) {
	id = NewEventID(prefix, tag)
	err = dbutil.SaveWithTTL(r.db, id, data, ttl)
	return
}

type IterFunc func(id, data []byte) bool

// Iter iterates over tracked events whose keys start with prefix+tag,
// starting after the event identified by afterID.
//
// Expected formats:
//   - prefix: key prefix ending with a colon, e.g. "news:html:"
//   - tag: tag or topic name ending with a colon, e.g. "topic:"
//   - afterID: event ID, e.g. "1775828208523200981-f2f1"
//
// Iteration stops when fn returns false.
func (r Repo) Iter(prefix, tag, afterID []byte, fn IterFunc) error {
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix = append(prefix, tag...) // news:html:topic:
		// todo: append may mutate the caller's prefix slice (when cap allows);
		// build a fresh slice instead.
		after := ExtractTsFromEventID(afterID)
		offset := make([]byte, 0, len(prefix)+len(after))
		offset = append(offset, prefix...)
		offset = append(offset, after...) // news:html:topic:1775828208523200981
		prefln := len(prefix)

		for it.Seek(offset); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			id := item.Key()[prefln:]

			if bytes.Equal(id, afterID) { // ignore first already fetched
				continue
			}

			val, _ := item.ValueCopy(nil) // todo: don't ignore the copy error; a failed copy sends nil data downstream
			if !fn(id, val) {
				break
			}
		}
		return nil
	})
}
