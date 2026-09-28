package messages

import (
	"github.com/dgraph-io/badger/v4"
)

// const keyPrefix = "msg:"

type Repo struct {
	db *badger.DB
}

func New(db *badger.DB) *Repo { return &Repo{db: db} }
