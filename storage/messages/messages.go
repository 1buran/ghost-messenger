// Package messages stores the chat history in BadgerDB.
package messages

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// maxSaveAttempts bounds retries of a transaction that lost a Badger conflict
// to a concurrent save.
const maxSaveAttempts = 3

// deleteBatch bounds how many messages one delete transaction touches, so a
// long conversation does not hit the Badger transaction size limit.
const deleteBatch = 512

// Repo stores message bodies and their indexes in BadgerDB.
type Repo struct {
	db *badger.DB
}

// New returns a Repo backed by db.
func New(db *badger.DB) *Repo {
	return &Repo{db: db}
}

// Save stores a message body, its indexes, status and direction in one
// transaction and returns the body-key suffix, <nano>:<uuid>. Outgoing messages
// also enter the send queue. It returns messages.ErrDuplicate when a message
// with the same id is already stored.
func (h Repo) Save(peer types.GhostID, id, data []byte, status msg.Status, direction msg.Direction) ([]byte, error) {
	return h.save(peer, id, data, status, direction, true)
}

// SaveSynced stores a replicated message. It is shaped like an outgoing message
// for the projection, but it is not added to the send queue: the origin device
// already published it.
func (h Repo) SaveSynced(peer types.GhostID, id, data []byte, status msg.Status, direction msg.Direction) ([]byte, error) {
	return h.save(peer, id, data, status, direction, false)
}

func (h Repo) save(
	peer types.GhostID,
	id, data []byte,
	status msg.Status,
	direction msg.Direction,
	queue bool,
) ([]byte, error) {
	if peer == "" {
		return nil, errors.New("peer is empty")
	}
	if len(id) == 0 {
		return nil, errors.New("message id is empty")
	}
	if !status.Valid() {
		return nil, fmt.Errorf("message status %d is unknown", status)
	}
	if direction > msg.Outgoing {
		return nil, fmt.Errorf("message direction %d is unknown", direction)
	}
	if direction == msg.Incoming && status != msg.Received {
		return nil, errors.New("incoming message must be received")
	}
	if direction == msg.Outgoing && status == msg.Received {
		return nil, errors.New("outgoing message cannot be received")
	}

	nano := appendNano(nil, time.Now().UnixNano())
	suffix := messageSuffix(nano, id)

	var err error
	for range maxSaveAttempts {
		err = h.db.Update(func(txn *badger.Txn) error {
			switch _, err := txn.Get(metaKey(id)); {
			case err == nil:
				return msg.ErrDuplicate
			case !errors.Is(err, badger.ErrKeyNotFound):
				return err
			}

			if err := txn.Set(bodyKey(suffix), data); err != nil {
				return err
			}
			// The index key carries the whole suffix, so its value is empty.
			if err := txn.Set(peerKey(peer, suffix), nil); err != nil {
				return err
			}
			// Every outgoing message is indexed until the peer acknowledges it
			// or the send fails permanently.
			if queue && direction == msg.Outgoing {
				if err := txn.Set(queueKey(peer, suffix), nil); err != nil {
					return err
				}
			}
			value, err := appendMeta(nil, status, direction, peer, nano)
			if err != nil {
				return err
			}
			return txn.Set(metaKey(id), value)
		})
		if !errors.Is(err, badger.ErrConflict) {
			break
		}
	}
	if err != nil {
		if errors.Is(err, msg.ErrDuplicate) {
			return nil, msg.ErrDuplicate
		}
		return nil, fmt.Errorf("failed to save message: %w", err)
	}

	return suffix, nil
}

// UpdateStatus atomically updates the delivery status of the message with the
// given id. update receives the current status and returns the next one; it
// must be pure and may be called more than once.
func (h Repo) UpdateStatus(id []byte, update func(current msg.Status) msg.Status) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}

	apply := func(txn *badger.Txn) error {
		current, err := metaByID(txn, id)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return msg.ErrNotFound
		}
		if err != nil {
			return err
		}
		if current.status == msg.Deleted {
			return nil
		}
		next := update(current.status)
		if next == current.status {
			return nil
		}
		if !next.Valid() {
			return fmt.Errorf("message status %d is unknown", next)
		}
		if current.direction == msg.Incoming && next != msg.Received {
			return errors.New("incoming message must be received")
		}
		if current.direction == msg.Outgoing && next == msg.Received {
			return errors.New("outgoing message cannot be received")
		}
		value, err := appendMeta(nil, next, current.direction, current.peer, current.nano)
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
	if err != nil {
		return fmt.Errorf("failed to update message status: %w", err)
	}
	return nil
}

// Load returns up to limit messages of the peer, oldest first. before is the
// Key of the oldest message already loaded; an empty before starts from the
// newest message. The returned page is meant to be prepended above the loaded
// messages.
func (h Repo) Load(peer types.GhostID, before []byte, limit int) ([]msg.Message, error) {
	if peer == "" {
		return nil, errors.New("peer is empty")
	}
	return h.page(peerKeyPrefix(peer), before, limit, false)
}

// Feed returns up to limit messages across all conversations, oldest first.
// before is the Key of the oldest message already loaded; an empty before
// starts from the newest message.
func (h Repo) Feed(before []byte, limit int) ([]msg.Message, error) {
	return h.page(bodyPrefix, before, limit, true)
}

// Delete removes every message of the peer: the conversation index, the bodies
// and their metadata. It is idempotent.
func (h Repo) Delete(peer types.GhostID) error {
	if peer == "" {
		return errors.New("peer is empty")
	}

	prefix := peerKeyPrefix(peer)
	for {
		var suffixes [][]byte

		err := h.db.View(func(txn *badger.Txn) error {
			opts := badger.DefaultIteratorOptions
			opts.PrefetchValues = false

			it := txn.NewIterator(opts)
			defer it.Close()

			for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
				key := it.Item().Key()
				suffix := make([]byte, len(key)-len(prefix))
				copy(suffix, key[len(prefix):])
				suffixes = append(suffixes, suffix)
				if len(suffixes) == deleteBatch {
					break
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("failed to load messages of the peer: %w", err)
		}
		if len(suffixes) == 0 {
			return nil
		}

		for range maxSaveAttempts {
			err = h.db.Update(func(txn *badger.Txn) error {
				for _, key := range reactionKeysByMessages(txn, suffixes) {
					if err := txn.Delete(key); err != nil {
						return err
					}
				}
				for _, suffix := range suffixes {
					if err := txn.Delete(peerKey(peer, suffix)); err != nil {
						return err
					}
					if err := txn.Delete(queueKey(peer, suffix)); err != nil {
						return err
					}
					if err := txn.Delete(bodyKey(suffix)); err != nil {
						return err
					}
					if id := idFromSuffix(suffix); len(id) > 0 {
						if err := txn.Delete(metaKey(id)); err != nil {
							return err
						}
					}
				}
				return nil
			})
			if !errors.Is(err, badger.ErrConflict) {
				break
			}
		}
		if err != nil {
			return fmt.Errorf("failed to delete messages of the peer: %w", err)
		}
	}
}

// RawMessage returns the stored body of the message with the given protocol ID.
func (h Repo) RawMessage(id []byte) ([]byte, error) {
	if len(id) == 0 {
		return nil, errors.New("message id is empty")
	}

	var body []byte
	err := h.db.View(func(txn *badger.Txn) error {
		m, err := metaByID(txn, id)
		if err != nil {
			return err
		}
		if m.status == msg.Deleted {
			return msg.ErrDeleted
		}
		suffix := make([]byte, 0, nanoWidth+1+len(id))
		suffix = append(suffix, m.nano...)
		suffix = append(suffix, ':')
		suffix = append(suffix, id...)
		bodyItem, err := txn.Get(bodyKey(suffix))
		if err != nil {
			return err
		}
		body, err = bodyItem.ValueCopy(nil)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load message body: %w", err)
	}
	return body, nil
}

// After returns messages stored after the given message ID, oldest first.
func (h Repo) After(peer types.GhostID, after []byte, limit int) ([]msg.Message, error) {
	if len(after) == 0 {
		return nil, nil
	}

	var m meta
	err := h.db.View(func(txn *badger.Txn) error {
		var err error
		m, err = metaByID(txn, after)
		return err
	})
	if errors.Is(err, badger.ErrKeyNotFound) {
		return nil, msg.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load update cursor: %w", err)
	}
	if peer != "" && m.peer != peer {
		return nil, msg.ErrNotFound
	}

	prefix := bodyPrefix
	prefetchValues := true
	if peer != "" {
		prefix = peerKeyPrefix(peer)
		prefetchValues = false
	}
	return h.scan(scanOpts{
		prefix:         prefix,
		cursor:         messageSuffix(m.nano, after),
		limit:          limit,
		prefetchValues: prefetchValues,
	})
}

// HistoryMessage returns the projection row needed to render a history item.
// Unlike Message, a deleted message is returned as a placeholder without its
// wiped body, so a synced DELETE can replace the visible row.
func (h Repo) HistoryMessage(id []byte) (msg.Message, error) {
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

		timestamp, err := strconv.ParseInt(string(m.nano), 10, 64)
		if err != nil {
			return fmt.Errorf("failed to parse message timestamp: %w", err)
		}
		result = msg.Message{
			Cursor:    messageSuffix(m.nano, id),
			Timestamp: timestamp,
			Peer:      m.peer,
			Direction: m.direction,
			Status:    m.status,
		}
		if m.status == msg.Deleted {
			return nil
		}

		data, err := bodyBySuffix(txn, result.Cursor)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return msg.ErrNotFound
		}
		if err != nil {
			return err
		}
		result.Data = data

		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = true
		it := txn.NewIterator(opts)
		defer it.Close()
		result.Reactions, err = reactionByID(it, id)
		return err
	})
	if errors.Is(err, badger.ErrKeyNotFound) {
		return msg.Message{}, msg.ErrNotFound
	}
	if err != nil {
		return msg.Message{}, fmt.Errorf("failed to load history message: %w", err)
	}
	return result, nil
}

// page scans prefix, newest first, and returns up to limit messages oldest
// first. prefetchValues is true for the feed, where the iterator value is the
// body; conversations scan an index with empty values and load the body by
// suffix.
func (h Repo) page(prefix, before []byte, limit int, prefetchValues bool) ([]msg.Message, error) {
	return h.scan(scanOpts{
		prefix:         prefix,
		cursor:         before,
		limit:          limit,
		prefetchValues: prefetchValues,
		reverse:        true,
	})
}

// scanOpts describes one walk over a message key prefix.
type scanOpts struct {
	prefix         []byte
	cursor         []byte
	limit          int
	prefetchValues bool
	reverse        bool
	inclusive      bool
	prefilter      func([]byte) bool
	keep           func(msg.Message) bool
}

// scan walks prefix in the requested direction and returns up to limit messages
// oldest first. An empty cursor starts at the newest message of a reverse scan
// or the oldest message of a forward one. The cursor itself is skipped unless
// inclusive is set; prefilter checks raw bodies before their metadata is read,
// and keep filters built messages before their reactions are loaded.
func (h Repo) scan(opts scanOpts) ([]msg.Message, error) {
	limit := normalizeLimit(opts.limit)
	items := make([]msg.Message, 0, limit)

	err := h.db.View(func(txn *badger.Txn) error {
		iterOpts := badger.DefaultIteratorOptions
		iterOpts.Reverse = opts.reverse
		iterOpts.PrefetchValues = opts.prefetchValues

		it := txn.NewIterator(iterOpts)
		defer it.Close()

		reactionOpts := badger.DefaultIteratorOptions
		reactionOpts.PrefetchValues = true
		reactions := txn.NewIterator(reactionOpts)
		defer reactions.Close()

		cursorKey := make([]byte, 0, len(opts.prefix)+len(opts.cursor))
		cursorKey = append(cursorKey, opts.prefix...)
		cursorKey = append(cursorKey, opts.cursor...)

		seek := make([]byte, 0, len(cursorKey)+1)
		seek = append(seek, cursorKey...)
		switch {
		case opts.reverse && len(opts.cursor) == 0:
			seek = append(seek, 0xFF)
		case opts.reverse && opts.inclusive:
			seek = append(seek, 0x00)
		}
		it.Seek(seek)

		// Badger does not check IteratorOptions.Prefix in reverse mode, so the
		// range has to be guarded by hand.
		for ; it.Valid() && bytes.HasPrefix(it.Item().Key(), opts.prefix); it.Next() {
			key := it.Item().Key()
			if len(opts.cursor) > 0 && !opts.inclusive && bytes.Equal(key, cursorKey) {
				continue // the cursor message was already shown
			}

			suffix := make([]byte, len(key)-len(opts.prefix))
			copy(suffix, key[len(opts.prefix):])

			id := idFromSuffix(suffix)
			if len(id) == 0 {
				continue // a malformed suffix
			}

			var (
				data []byte
				err  error
			)
			if opts.prefetchValues {
				data, err = it.Item().ValueCopy(nil)
			} else {
				data, err = bodyBySuffix(txn, suffix)
			}
			if errors.Is(err, badger.ErrKeyNotFound) {
				continue // a dangling index entry
			}
			if err != nil {
				return err
			}
			// The raw body is filtered before msg:meta and reactions are read.
			if opts.prefilter != nil && !opts.prefilter(data) {
				continue
			}

			m, err := metaByID(txn, id)
			if errors.Is(err, badger.ErrKeyNotFound) {
				continue // a legacy record without msg:meta
			}
			if err != nil {
				return err
			}
			if !bytes.Equal(m.nano, suffix[:nanoWidth]) {
				return errors.New("message meta nano does not match its key")
			}
			timestamp, err := strconv.ParseInt(string(m.nano), 10, 64)
			if err != nil {
				return fmt.Errorf("failed to parse message timestamp: %w", err)
			}

			item := msg.Message{
				Cursor:    suffix,
				Timestamp: timestamp,
				Peer:      m.peer,
				Direction: m.direction,
				Status:    m.status,
				Data:      data,
			}
			if opts.keep != nil && !opts.keep(item) {
				continue
			}

			reactionByAuthor, err := reactionByID(reactions, id)
			if err != nil {
				return err
			}
			item.Reactions = reactionByAuthor

			items = append(items, item)
			if len(items) == limit {
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load message page: %w", err)
	}

	if opts.reverse {
		slices.Reverse(items)
	}
	return items, nil
}
