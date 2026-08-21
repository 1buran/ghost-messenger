package rooms

import (
	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
)

const keyPrefix = "rooms:"

type Repo struct {
	db *badger.DB
}

func New(db *badger.DB) *Repo { return &Repo{db: db} }

func (r Repo) Save(room string) error {
	return dbutil.Save(r.db, keyPrefix+room, []byte("1"))
}

func (r Repo) Delete(room string) error {
	return dbutil.Delete(r.db, keyPrefix+room)
}

func (r Repo) Load() (rooms []string, err error) {
	prefix := []byte(keyPrefix)
	preln := len(prefix)
	if err := r.db.View(func(txn *badger.Txn) error {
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
