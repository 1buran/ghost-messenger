package specs

import (
	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
	"github.com/dgraph-io/badger/v4"
)

const keyPrefix = "spec:"

type Repo struct {
	db *badger.DB
}

func New(db *badger.DB) *Repo { return &Repo{db: db} }

func (r Repo) Update(id string, data []byte) error {
	return dbutil.Save(r.db, keyPrefix+id, data)
}

func (r Repo) Load(id string) ([]byte, error) {
	return dbutil.Load(r.db, keyPrefix+id)
}

func (r Repo) Delete(id string) error {
	return dbutil.Delete(r.db, keyPrefix+id)
}
