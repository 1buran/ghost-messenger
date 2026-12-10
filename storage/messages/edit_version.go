package messages

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"
)

// EditVersion returns the UUIDv7 event id of the newest applied edit.
func (h Repo) EditVersion(id []byte) (string, bool, error) {
	if len(id) == 0 {
		return "", false, errors.New("message id is empty")
	}
	var eventID string
	err := h.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get(editVersionKey(id))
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
		if len(value) == 0 {
			return errors.New("edit version is empty")
		}
		eventID = string(value)
		return nil
	})
	if err != nil {
		return "", false, fmt.Errorf("failed to load edit version: %w", err)
	}
	return eventID, eventID != "", nil
}

// SetEditVersion records the UUIDv7 event id of the newest applied edit.
func (h Repo) SetEditVersion(id []byte, eventID string) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}
	if eventID == "" {
		return errors.New("edit event id is empty")
	}
	if err := h.db.Update(func(txn *badger.Txn) error {
		return txn.Set(editVersionKey(id), []byte(eventID))
	}); err != nil {
		return fmt.Errorf("failed to save edit version: %w", err)
	}
	return nil
}
