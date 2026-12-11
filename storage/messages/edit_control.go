package messages

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
)

// editControlPrefix maps an EDIT control id to the message it changes. Other
// account devices do not store the control as a projection row, but they need
// this mapping to apply the control's ACK later.
var editControlPrefix = []byte("msg:edit-control:")

func editControlKey(editID string) []byte {
	key := make([]byte, 0, len(editControlPrefix)+len(editID))
	key = append(key, editControlPrefix...)
	return append(key, editID...)
}

// SaveEditControl records the target of an EDIT control. The mapping is
// idempotent: replaying the same event keeps the first target.
func (h Repo) SaveEditControl(editID, target string) error {
	if editID == "" {
		return errors.New("edit control id is empty")
	}
	if target == "" {
		return errors.New("edit target is empty")
	}
	key := editControlKey(editID)
	err := h.db.Update(func(txn *badger.Txn) error {
		if _, err := txn.Get(key); err == nil {
			return nil
		} else if !errors.Is(err, badger.ErrKeyNotFound) {
			return err
		}
		return txn.Set(key, []byte(target))
	})
	if err != nil {
		return fmt.Errorf("failed to save edit control: %w", err)
	}
	return nil
}

// EditControlTarget returns the target message of an EDIT control.
func (h Repo) EditControlTarget(editID string) (string, error) {
	if editID == "" {
		return "", errors.New("edit control id is empty")
	}
	var target []byte
	err := h.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get(editControlKey(editID))
		if errors.Is(err, badger.ErrKeyNotFound) {
			return msg.ErrNotFound
		}
		if err != nil {
			return err
		}
		target, err = item.ValueCopy(nil)
		return err
	})
	if errors.Is(err, msg.ErrNotFound) {
		return "", msg.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("failed to load edit control: %w", err)
	}
	return string(target), nil
}
