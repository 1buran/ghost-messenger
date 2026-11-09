// Package settings stores user preferences in BadgerDB under the settings:
// prefix.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
)

const quickReactionsKey = "settings:quick-reactions"

// Repo stores user preferences in BadgerDB.
type Repo struct {
	db *badger.DB
}

// New returns a Repo backed by db.
func New(db *badger.DB) *Repo {
	return &Repo{db: db}
}

// LoadQuickReactionCodes returns the stored quick reaction codes. The boolean
// is false when the preference has never been saved.
func (r Repo) LoadQuickReactionCodes() ([]string, bool, error) {
	value, err := dbutil.Load(r.db, quickReactionsKey)
	if errors.Is(err, badger.ErrKeyNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("failed to load quick reactions: %w", err)
	}

	var codes []string
	if err := json.Unmarshal(value, &codes); err != nil {
		return nil, false, fmt.Errorf("failed to decode quick reactions: %w", err)
	}
	return codes, true, nil
}

// SaveQuickReactionCodes stores the quick reaction codes.
func (r Repo) SaveQuickReactionCodes(codes []string) error {
	value, err := json.Marshal(codes)
	if err != nil {
		return fmt.Errorf("failed to encode quick reactions: %w", err)
	}
	if err := dbutil.Save(r.db, quickReactionsKey, value); err != nil {
		return fmt.Errorf("failed to save quick reactions: %w", err)
	}
	return nil
}
