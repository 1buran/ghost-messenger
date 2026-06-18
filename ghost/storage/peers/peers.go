package peers

import (
	"bytes"
	"errors"

	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
	"github.com/dgraph-io/badger/v4"
)

const (
	keyPrefix   = "peer:"
	aliasSuffix = ":alias"
	botSuffix   = ":bot"
)

type Repo struct {
	db *badger.DB
}

func New(db *badger.DB) *Repo { return &Repo{db: db} }

func (r Repo) Key(id, attr string) string { return keyPrefix + id + attr }
func (r Repo) KeyBot(id string) string    { return r.Key(id, botSuffix) }
func (r Repo) KeyAlias(id string) string  { return r.Key(id, aliasSuffix) }

func (r Repo) SetBotFlag(id string) error {
	return dbutil.Save(r.db, r.KeyBot(id), []byte("1"))
}

func (r Repo) SetAlias(id, alias string) error {
	return dbutil.Save(r.db, r.KeyAlias(id), []byte(alias))
}

func (r Repo) Delete(id string) error {
	if id == "" { // note: don't remove all peers from db! Check input params!
		return nil
	}
	return dbutil.DeleteAll(r.db, []byte(keyPrefix+id))
}

func (r Repo) BotFlag(id string) bool {
	if _, err := dbutil.Load(
		r.db, r.KeyBot(id),
	); errors.Is(err, badger.ErrKeyNotFound) {
		return false
	}
	return true
}

type LoadFunc func(id, alias string, bot bool)

func (r Repo) Load(fn LoadFunc) error {
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix, aliasSuf := []byte(keyPrefix), []byte(aliasSuffix)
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
			if _, err = txn.Get([]byte(r.KeyBot(id))); err == nil {
				bot = true
			}

			fn(id, alias, bot)
		}
		return nil
	})
}
