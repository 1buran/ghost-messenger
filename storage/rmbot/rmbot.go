// Package rmbot stores the queue of contacts whose removal is waiting for
// the peer to confirm it.
package rmbot

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/types"
)

const keyPrefix = "rmbot:"

// Repo stores staged contact removals in BadgerDB.
type Repo struct {
	db *badger.DB
}

// New returns a Repo backed by db.
func New(db *badger.DB) *Repo {
	return &Repo{db: db}
}

func (r Repo) key(id types.GhostID) []byte {
	return []byte(keyPrefix + string(id))
}

// Stage records a pending removal unless the contact already has an entry.
func (r Repo) Stage(id types.GhostID) error {
	if id == "" {
		return errors.New("contact id is empty")
	}

	return r.db.Update(func(txn *badger.Txn) error {
		_, err := txn.Get(r.key(id))
		switch {
		case err == nil:
			return nil
		case !errors.Is(err, badger.ErrKeyNotFound):
			return err
		}
		return txn.Set(r.key(id), []byte{byte(sweeper.StatePending)})
	})
}

// Confirm marks a pending removal as confirmed and reports whether the contact
// has a removal entry.
func (r Repo) Confirm(id types.GhostID) (bool, error) {
	if id == "" {
		return false, errors.New("contact id is empty")
	}

	var staged bool
	err := r.db.Update(func(txn *badger.Txn) error {
		item, err := txn.Get(r.key(id))
		if errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		value, err := item.ValueCopy(nil)
		if err != nil {
			return err
		}
		state, err := parseState(value)
		if err != nil {
			return err
		}

		staged = true
		if state == sweeper.StateConfirmed {
			return nil
		}
		return txn.Set(r.key(id), []byte{byte(sweeper.StateConfirmed)})
	})
	return staged, err
}

// State returns the removal state of the contact.
func (r Repo) State(id types.GhostID) (sweeper.State, bool, error) {
	if id == "" {
		return 0, false, errors.New("contact id is empty")
	}

	var (
		state  sweeper.State
		staged bool
	)
	err := r.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get(r.key(id))
		if errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		value, err := item.ValueCopy(nil)
		if err != nil {
			return err
		}
		state, err = parseState(value)
		if err != nil {
			return err
		}
		staged = true
		return nil
	})
	return state, staged, err
}

// Load iterates over every staged rmbot.
func (r Repo) Load(fn func(id types.GhostID, state sweeper.State) bool) error {
	prefix := []byte(keyPrefix)
	preln := len(prefix)

	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			value, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			state, err := parseState(value)
			if err != nil {
				return err
			}
			id := types.GhostID(item.Key()[preln:])
			if !fn(id, state) {
				break
			}
		}
		return nil
	})
}

// Delete drops the removal entry.
func (r Repo) Delete(id types.GhostID) error {
	if id == "" {
		return errors.New("contact id is empty")
	}
	return dbutil.Delete(r.db, keyPrefix+string(id))
}

func parseState(value []byte) (sweeper.State, error) {
	if len(value) != 1 {
		return 0, fmt.Errorf("rmbot state has invalid length %d", len(value))
	}
	state := sweeper.State(value[0])
	switch state {
	case sweeper.StatePending, sweeper.StateConfirmed:
		return state, nil
	default:
		return 0, fmt.Errorf("rmbot state %d is unknown", value[0])
	}
}
