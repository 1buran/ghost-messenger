package messages

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
)

// DeferDelete records a DELETE whose target has not arrived yet. The tombstone
// prevents a later copy of the message from being saved.
func (h Repo) DeferDelete(id []byte) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}
	return h.db.Update(func(txn *badger.Txn) error {
		return txn.Set(deletedKey(id), nil)
	})
}

// MarkDeleted wipes the message payload in one transaction: it replaces the
// body with data, drops the outgoing queue entry, removes the reactions and sets
// the Deleted status. On success it returns nil when the peer may hold a copy
// and needs a DELETE, or messages.ErrNotSent when it cannot (an incoming message
// or one that never left the outgoing queue). A missing message returns
// messages.ErrNotFound, an already deleted one returns messages.ErrDeleted.
func (h Repo) MarkDeleted(id, data []byte) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}
	if len(data) == 0 {
		return errors.New("deleted message body is empty")
	}

	notSent := false
	err := h.updateMeta(id, func(txn *badger.Txn, m meta) (msg.Status, bool, error) {
		notSent = false
		if m.status == msg.Deleted {
			return m.status, false, msg.ErrDeleted
		}

		suffix := id
		notSent = m.direction == msg.Incoming
		if !notSent && m.status == msg.Queued {
			// The queue value is the last attempt time. An empty value means the
			// message was never written, so the peer cannot have a copy. A
			// missing queue entry is inconsistent; retry the deletion path
			// conservatively.
			notSent = true
			item, err := txn.Get(queueKey(m.peer, id))
			switch {
			case errors.Is(err, badger.ErrKeyNotFound):
				notSent = false
			case err != nil:
				return m.status, false, err
			default:
				value, err := item.ValueCopy(nil)
				if err != nil {
					return m.status, false, err
				}
				notSent = len(value) == 0
			}
		}

		if err := txn.Set(deletedKey(id), nil); err != nil {
			return m.status, false, err
		}
		if err := txn.Set(bodyKey(id), data); err != nil {
			return m.status, false, err
		}
		if err := txn.Delete(queueKey(m.peer, id)); err != nil {
			return m.status, false, err
		}
		for _, key := range reactionKeysByMessages(txn, [][]byte{suffix}) {
			if err := txn.Delete(key); err != nil {
				return m.status, false, err
			}
		}

		return msg.Deleted, true, nil
	})
	switch {
	case errors.Is(err, msg.ErrDeleted):
		return msg.ErrDeleted
	case err != nil:
		return fmt.Errorf("failed to mark message deleted: %w", err)
	case notSent:
		return msg.ErrNotSent
	}
	return nil
}
