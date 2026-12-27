package messages

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// DeferDelete records a DELETE whose target has not arrived yet. The tombstone
// prevents a later copy of the message from being saved with its content.
func (h Repo) DeferDelete(id []byte) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}
	return h.db.Update(func(txn *badger.Txn) error {
		return txn.Set(deletedKey(id), nil)
	})
}

// SaveDeleted stores a deleted placeholder for a message whose tombstone was
// recorded before the message arrived. The caller passes the wiped identity
// body, so the content never reaches storage. An existing row is left untouched
// and reported as messages.ErrDuplicate.
func (h Repo) SaveDeleted(peer types.GhostID, id, data []byte, direction msg.Direction) error {
	if peer == "" {
		return errors.New("peer is empty")
	}
	if len(id) == 0 {
		return errors.New("message id is empty")
	}
	if len(data) == 0 {
		return errors.New("deleted message body is empty")
	}
	if direction > msg.Outgoing {
		return fmt.Errorf("message direction %d is unknown", direction)
	}

	var err error
	for range maxSaveAttempts {
		err = h.db.Update(func(txn *badger.Txn) error {
			switch _, err := txn.Get(metaKey(id)); {
			case err == nil:
				return msg.ErrDuplicate
			case !errors.Is(err, badger.ErrKeyNotFound):
				return err
			}
			if err := txn.Set(deletedKey(id), nil); err != nil {
				return err
			}
			if err := txn.Set(bodyKey(id), data); err != nil {
				return err
			}
			if err := txn.Set(peerKey(peer, id), nil); err != nil {
				return err
			}
			value, err := appendMeta(nil, msg.Deleted, direction, peer)
			if err != nil {
				return err
			}
			return txn.Set(metaKey(id), value)
		})
		if !errors.Is(err, badger.ErrConflict) {
			break
		}
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, msg.ErrDuplicate):
		return msg.ErrDuplicate
	default:
		return fmt.Errorf("failed to save deleted message: %w", err)
	}
}

// MarkDeleted wipes the message payload in one transaction: it replaces the
// body with data, drops the outgoing queue entry, removes the reactions and sets
// the Deleted status. Any message that may be present on the peer needs a
// DELETE, incoming included: on success it returns nil, or messages.ErrNotSent
// when the message never left the outgoing queue. A missing message returns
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
		if m.status == msg.Queued {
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
