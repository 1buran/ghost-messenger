package specs

import (
	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
	"github.com/1buran/ghost-messenger/ghost/types"
)

const keyPrefix = "spec:"

type Repo struct {
	db *badger.DB
}

func New(db *badger.DB) *Repo { return &Repo{db: db} }

func (r Repo) Key(id types.GhostID) string { return keyPrefix + string(id) }

func (r Repo) Update(id types.GhostID, data []byte) error {
	return dbutil.Save(r.db, r.Key(id), data)
}

func (r Repo) Load(id types.GhostID) ([]byte, error) {
	return dbutil.Load(r.db, r.Key(id))
}

func (r Repo) Delete(id types.GhostID) error {
	return dbutil.Delete(r.db, r.Key(id))
}
