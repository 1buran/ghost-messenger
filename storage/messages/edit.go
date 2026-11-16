package messages

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// Message returns one stored message by ID, including its body and reactions.
// A deleted message returns messages.ErrDeleted, a missing one
// messages.ErrNotFound.
func (h Repo) Message(id []byte) (msg.Message, error) {
	if len(id) == 0 {
		return msg.Message{}, errors.New("message id is empty")
	}

	var result msg.Message
	err := h.db.View(func(txn *badger.Txn) error {
		m, err := metaByID(txn, id)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return msg.ErrNotFound
		}
		if err != nil {
			return err
		}
		if m.status == msg.Deleted {
			return msg.ErrDeleted
		}

		suffix := messageSuffix(m.nano, id)
		data, err := bodyBySuffix(txn, suffix)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return msg.ErrNotFound
		}
		if err != nil {
			return err
		}

		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = true
		it := txn.NewIterator(opts)
		defer it.Close()

		reactions, err := reactionByID(it, id)
		if err != nil {
			return err
		}
		timestamp, err := strconv.ParseInt(string(m.nano), 10, 64)
		if err != nil {
			return fmt.Errorf("failed to parse message timestamp: %w", err)
		}

		result = msg.Message{
			Cursor:    suffix,
			Timestamp: timestamp,
			Peer:      m.peer,
			Direction: m.direction,
			Status:    m.status,
			Data:      data,
			Reactions: reactions,
		}
		return nil
	})
	switch {
	case errors.Is(err, msg.ErrDeleted):
		return msg.Message{}, msg.ErrDeleted
	case errors.Is(err, msg.ErrNotFound):
		return msg.Message{}, msg.ErrNotFound
	case err != nil:
		return msg.Message{}, fmt.Errorf("failed to load message: %w", err)
	}
	return result, nil
}

// MarkEdited replaces the message payload in one transaction. When the message
// may already be on the peer it becomes Redacted and leaves the outgoing queue;
// an incoming message also becomes Redacted. A queued message has not been
// delivered yet, even after a failed attempt, so it keeps its status and queue
// entry and is sent with the edited body. The result is nil when the peer needs
// an EDIT, or messages.ErrNotSent when it does not. A missing message returns
// messages.ErrNotFound, a deleted one messages.ErrDeleted.
func (h Repo) MarkEdited(id, data []byte) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}
	if len(data) == 0 {
		return errors.New("edited message body is empty")
	}

	notSent := false
	err := h.updateMeta(id, func(txn *badger.Txn, m meta) (msg.Status, bool, error) {
		notSent = false
		if m.status == msg.Deleted {
			return m.status, false, msg.ErrDeleted
		}

		suffix := messageSuffix(m.nano, id)
		if err := txn.Set(bodyKey(suffix), data); err != nil {
			return m.status, false, err
		}

		// Queued and Sending are not confirmed delivery states. A queued
		// message has never been written; a sending one may still fail. Keep
		// the queue entry so a failed attempt sends the edited body.
		notSent = m.direction == msg.Incoming ||
			m.status == msg.Queued ||
			m.status == msg.Sending
		if notSent {
			if m.direction == msg.Incoming {
				return msg.Redacted, true, nil
			}
			return m.status, false, nil
		}

		if err := txn.Delete(queueKey(m.peer, suffix)); err != nil {
			return m.status, false, err
		}
		return msg.Redacted, true, nil
	})
	switch {
	case errors.Is(err, msg.ErrDeleted):
		return msg.ErrDeleted
	case err != nil:
		return fmt.Errorf("failed to mark message edited: %w", err)
	case notSent:
		return msg.ErrNotSent
	}
	return nil
}

// MarkEditDelivered records that the peer acknowledged the EDIT of id. The
// edited message keeps its redacted marker and becomes delivered. A duplicate
// ACK is a no-op here; the caller still publishes the Ack frame.
func (h Repo) MarkEditDelivered(id []byte, from types.GhostID) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}
	if from == "" {
		return errors.New("ack sender is empty")
	}

	err := h.updateMeta(id, func(_ *badger.Txn, m meta) (msg.Status, bool, error) {
		if m.peer != from {
			return m.status, false, msg.ErrSenderMismatch
		}
		if m.direction != msg.Outgoing || m.status != msg.Redacted {
			return m.status, false, nil
		}
		return msg.RedactedDelivered, true, nil
	})
	if err != nil {
		return fmt.Errorf("failed to mark edit delivered: %w", err)
	}
	return nil
}
