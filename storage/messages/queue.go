package messages

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// StartSend atomically moves the message from Queued to Sending and returns
// its peer. It reports false when another sender already owns the message or
// the message is not queued anymore.
func (h Repo) StartSend(id []byte) (msg.QueuedMessage, bool, error) {
	if len(id) == 0 {
		return msg.QueuedMessage{}, false, errors.New("message id is empty")
	}

	var (
		item    msg.QueuedMessage
		started bool
	)
	err := h.updateMeta(id, func(txn *badger.Txn, m meta) (msg.Status, bool, error) {
		item = msg.QueuedMessage{}
		started = false
		if m.status != msg.Queued {
			return m.status, false, nil
		}
		if m.direction != msg.Outgoing {
			return m.status, false, errors.New("incoming message cannot be sent")
		}

		key := queueKey(m.peer, messageSuffix(m.nano, id))
		if err := txn.Set(key, appendNano(nil, time.Now().UnixNano())); err != nil {
			return m.status, false, err
		}

		item = msg.QueuedMessage{ID: bytes.Clone(id), Peer: m.peer}
		started = true
		return msg.Sending, true, nil
	})
	if err != nil {
		return msg.QueuedMessage{}, false, fmt.Errorf("failed to start message send: %w", err)
	}
	return item, started, nil
}

// QueuedIDs returns the IDs of the peer's messages in Queued state, oldest
// first.
func (h Repo) QueuedIDs(peer types.GhostID) ([][]byte, error) {
	if peer == "" {
		return nil, errors.New("peer is empty")
	}

	prefix := queueKeyPrefix(peer)
	var ids [][]byte

	err := h.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = false

		it := txn.NewIterator(opts)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			suffix := it.Item().Key()[len(prefix):]
			id := idFromSuffix(suffix)
			if len(id) == 0 {
				continue
			}

			m, err := metaByID(txn, id)
			if errors.Is(err, badger.ErrKeyNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if m.status != msg.Queued {
				continue
			}

			ids = append(ids, bytes.Clone(id))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load queued messages: %w", err)
	}
	return ids, nil
}

// SweepQueue applies the outgoing queue timeouts: messages older than ttl become
// Failed, while Sending and WaitForAck messages whose timeout elapsed return to
// Queued. A zero sendingTimeout requeues every Sending message; the startup
// recovery uses it because no send can still be in flight after a restart.
// Plain Queued messages are only checked for TTL here: they are sent when the
// peer appears online, not by the sweep. The result carries the expired IDs for
// the UI notification and the messages that were just requeued after a timeout.
func (h Repo) SweepQueue(now time.Time, ttl, sendingTimeout, ackTimeout time.Duration) (msg.SweepResult, error) {
	if ttl <= 0 {
		return msg.SweepResult{}, errors.New("queue ttl must be positive")
	}
	if sendingTimeout < 0 || ackTimeout < 0 {
		return msg.SweepResult{}, errors.New("queue timeouts must be non-negative")
	}

	type entry struct {
		id      []byte
		peer    types.GhostID
		status  msg.Status
		created time.Time
		attempt time.Time
	}

	var entries []entry
	err := h.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = true

		it := txn.NewIterator(opts)
		defer it.Close()

		for it.Seek(queuePrefix); it.ValidForPrefix(queuePrefix); it.Next() {
			key := it.Item().Key()
			rest := key[len(queuePrefix):]
			// The key is <peer>:<nano>:<uuid>; the peer is a base64url
			// GhostID, so the last colon starts the message ID.
			colon := bytes.LastIndexByte(rest, ':')
			if colon < 0 || colon == len(rest)-1 {
				continue
			}
			id := bytes.Clone(rest[colon+1:])

			m, err := metaByID(txn, id)
			if errors.Is(err, badger.ErrKeyNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if m.direction != msg.Outgoing {
				continue
			}

			value, err := it.Item().ValueCopy(nil)
			if err != nil {
				return err
			}
			entries = append(entries, entry{
				id:      id,
				peer:    m.peer,
				status:  m.status,
				created: parseNanoTime(m.nano),
				attempt: parseNanoTime(value),
			})
		}
		return nil
	})
	if err != nil {
		return msg.SweepResult{}, fmt.Errorf("failed to scan the outgoing queue: %w", err)
	}

	var (
		result msg.SweepResult
		errs   []error
		ready  = make(map[types.GhostID][][]byte)
	)
	for _, e := range entries {
		if now.Sub(e.created) >= ttl {
			changed, err := h.fail(e.id)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if changed {
				result.Expired = append(result.Expired, string(e.id))
			}
			continue
		}

		switch e.status {
		case msg.Sending:
			if sendingTimeout == 0 || now.Sub(e.attempt) >= sendingTimeout {
				if err := h.Requeue(e.id); err != nil {
					errs = append(errs, err)
					continue
				}
				ready[e.peer] = append(ready[e.peer], e.id)
			}
		case msg.WaitForAck:
			if now.Sub(e.attempt) >= ackTimeout {
				if err := h.Requeue(e.id); err != nil {
					errs = append(errs, err)
					continue
				}
				ready[e.peer] = append(ready[e.peer], e.id)
			}
		}
	}
	for peer, ids := range ready {
		result.Ready = append(result.Ready, msg.ReadyQueue{Peer: peer, IDs: ids})
	}
	slices.SortFunc(result.Ready, func(a, b msg.ReadyQueue) int {
		return cmp.Compare(a.Peer, b.Peer)
	})
	return result, errors.Join(errs...)
}

// MarkWaitForAck records that the transport wrote the message. The message
// stays queued until the peer acknowledges it.
func (h Repo) MarkWaitForAck(id []byte) error {
	err := h.updateMeta(id, func(txn *badger.Txn, m meta) (msg.Status, bool, error) {
		if m.status != msg.Sending && m.status != msg.Queued {
			return m.status, false, nil
		}
		key := queueKey(m.peer, messageSuffix(m.nano, id))
		if err := txn.Set(key, appendNano(nil, time.Now().UnixNano())); err != nil {
			return m.status, false, err
		}
		return msg.WaitForAck, true, nil
	})
	if err != nil {
		return fmt.Errorf("failed to mark message waiting for ack: %w", err)
	}
	return nil
}

// Requeue returns a message that was not delivered to the queue. The queue
// value keeps the last attempt time: a later deletion uses it to tell a message
// that never left the device from one that may already be on the peer.
func (h Repo) Requeue(id []byte) error {
	err := h.updateMeta(id, func(_ *badger.Txn, m meta) (msg.Status, bool, error) {
		if m.status != msg.Sending && m.status != msg.WaitForAck {
			return m.status, false, nil
		}
		return msg.Queued, true, nil
	})
	if err != nil {
		return fmt.Errorf("failed to requeue message: %w", err)
	}
	return nil
}

// Fail marks the message as permanently failed and removes it from the queue.
func (h Repo) Fail(id []byte) error {
	_, err := h.fail(id)
	return err
}

// fail marks the message as failed and reports whether the status changed.
func (h Repo) fail(id []byte) (bool, error) {
	changed := false
	err := h.updateMeta(id, func(txn *badger.Txn, m meta) (msg.Status, bool, error) {
		changed = false
		switch m.status {
		case msg.Delivered, msg.Received, msg.Failed, msg.Deleted, msg.Redacted, msg.RedactedDelivered:
			return m.status, false, nil
		}
		if err := txn.Delete(queueKey(m.peer, messageSuffix(m.nano, id))); err != nil {
			return m.status, false, err
		}
		changed = true
		return msg.Failed, true, nil
	})
	if err != nil {
		return false, fmt.Errorf("failed to fail message: %w", err)
	}
	return changed, nil
}

// Unqueue removes id from the outgoing queue without changing its status.
func (h Repo) Unqueue(id []byte) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}

	var err error
	for range maxSaveAttempts {
		err = h.db.Update(func(txn *badger.Txn) error {
			m, err := metaByID(txn, id)
			if errors.Is(err, badger.ErrKeyNotFound) {
				return msg.ErrNotFound
			}
			if err != nil {
				return err
			}
			if m.direction != msg.Outgoing {
				return nil
			}
			return txn.Delete(queueKey(m.peer, messageSuffix(m.nano, id)))
		})
		if !errors.Is(err, badger.ErrConflict) {
			break
		}
	}
	if errors.Is(err, msg.ErrNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("failed to unqueue message: %w", err)
	}
	return nil
}

// MarkDelivered applies an ACK from the given peer and removes the message
// from the queue. An ACK from another peer is rejected.
func (h Repo) MarkDelivered(id []byte, from types.GhostID) error {
	if from == "" {
		return errors.New("ack sender is empty")
	}

	err := h.updateMeta(id, func(txn *badger.Txn, m meta) (msg.Status, bool, error) {
		if m.peer != from {
			return m.status, false, msg.ErrSenderMismatch
		}
		if m.direction == msg.Incoming || m.status == msg.Received || m.status == msg.Deleted {
			return m.status, false, nil
		}
		if err := txn.Delete(queueKey(m.peer, messageSuffix(m.nano, id))); err != nil {
			return m.status, false, err
		}
		switch m.status {
		case msg.Redacted, msg.RedactedDelivered:
			// An edit keeps the redacted marker: the ACK only releases the
			// queue entry of the original send.
			return m.status, false, nil
		}
		return msg.Delivered, true, nil
	})
	if err != nil {
		return fmt.Errorf("failed to mark message delivered: %w", err)
	}
	return nil
}

// updateMeta applies a status transition in one transaction. The callback
// returns the next status and whether the metadata must be rewritten. It may
// also update the queue value in the same transaction.
func (h Repo) updateMeta(id []byte, fn func(txn *badger.Txn, m meta) (msg.Status, bool, error)) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}

	apply := func(txn *badger.Txn) error {
		m, err := metaByID(txn, id)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return msg.ErrNotFound
		}
		if err != nil {
			return err
		}

		next, changed, err := fn(txn, m)
		if err != nil {
			return err
		}
		if !changed {
			return nil
		}
		if !next.Valid() {
			return fmt.Errorf("message status %d is unknown", next)
		}
		if m.direction == msg.Incoming {
			switch next {
			case msg.Received, msg.Deleted, msg.Redacted:
			default:
				return errors.New("incoming message must be received, deleted or redacted")
			}
		}
		if m.direction == msg.Outgoing && next == msg.Received {
			return errors.New("outgoing message cannot be received")
		}

		value, err := appendMeta(nil, next, m.direction, m.peer, m.nano)
		if err != nil {
			return err
		}
		return txn.Set(metaKey(id), value)
	}

	var err error
	for range maxSaveAttempts {
		err = h.db.Update(apply)
		if !errors.Is(err, badger.ErrConflict) {
			break
		}
	}
	return err
}

// parseNanoTime parses a stored Unix nanosecond timestamp. An empty or
// malformed value becomes the zero time, so a broken record is treated as
// stale instead of blocking the sweep.
func parseNanoTime(value []byte) time.Time {
	ns, err := strconv.ParseInt(string(value), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(0, ns)
}
