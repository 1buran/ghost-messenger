package msglog

import (
	"bytes"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/dgraph-io/badger/v4"

	msglog "github.com/1buran/ghost-messenger/msglog"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// Repo stores the append-only msglog in BadgerDB.
type Repo struct {
	db *badger.DB
}

// New returns a Repo backed by db.
func New(db *badger.DB) *Repo {
	return &Repo{db: db}
}

// appendEvent stores an immutable chat event. Duplicate event IDs are
// ignored; the first stored copy wins.
func (h Repo) appendEvent(event *protocol.GhostMessagesLog) error {
	message, err := validateEvent(event)
	if err != nil {
		return err
	}

	chat := types.GhostID(event.GetChatId())
	origin := originFromEvent(event, message)
	key := eventKey(chat, origin, message.GetOriginSeq())
	idKey := eventIDKey(message.GetId())
	data, err := proto.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal msglog entry: %w", err)
	}

	err = h.db.Update(func(txn *badger.Txn) error {
		if _, err := txn.Get(idKey); err == nil {
			return nil
		} else if !errors.Is(err, badger.ErrKeyNotFound) {
			return err
		}
		if _, err := txn.Get(key); err == nil {
			return txn.Set(idKey, key)
		} else if !errors.Is(err, badger.ErrKeyNotFound) {
			return err
		}

		if err := txn.Set(key, data); err != nil {
			return err
		}
		if err := txn.Set(idKey, key); err != nil {
			return err
		}
		return setHead(txn, chat, origin, message.GetOriginSeq())
	})
	if err != nil {
		return fmt.Errorf("failed to append msglog entry: %w", err)
	}
	return nil
}

// createEvent returns the stored event when messageID is already
// created. Otherwise it allocates the next origin sequence and stores the
// event built by build in one transaction.
func (h Repo) createEvent(
	chat types.GhostID,
	device types.PeerID,
	account types.GhostID,
	messageID string,
	gen uint64,
	build msglog.Builder,
) (*protocol.GhostMessagesLog, error) {
	if chat == "" || device == "" || account == "" || messageID == "" {
		return nil, errors.New("msglog create identity is empty")
	}
	if gen == 0 {
		return nil, errors.New("msglog generation is zero")
	}
	if build == nil {
		return nil, errors.New("msglog builder is nil")
	}

	origin := OriginKey{Account: account, Device: device, Gen: gen}
	var created *protocol.GhostMessagesLog
	err := h.db.Update(func(txn *badger.Txn) error {
		if _, err := txn.Get(eventIDKey(messageID)); err == nil {
			entry, err := findEvent(txn, chat, messageID)
			if errors.Is(err, msglog.ErrEventNotFound) {
				return errors.New("message ID already belongs to another chat")
			}
			if err != nil {
				return err
			}
			oldMessage, err := validateEvent(entry.event)
			if err != nil {
				return err
			}
			candidate, err := build(oldMessage.GetOriginGen(), oldMessage.GetOriginSeq())
			if err != nil {
				return err
			}
			candidateMessage, err := validateEvent(candidate)
			if err != nil {
				return err
			}
			if candidate.GetChatId() != string(chat) ||
				candidate.GetDeviceId() != string(device) ||
				candidateMessage.GetSenderId() != string(account) ||
				candidateMessage.GetId() != messageID {
				return errors.New("msglog builder returned a mismatched event")
			}
			if !bytes.Equal(candidate.GetPayload(), entry.event.GetPayload()) {
				data, err := proto.Marshal(candidate)
				if err != nil {
					return fmt.Errorf("failed to marshal replaced msglog entry: %w", err)
				}
				if err := txn.Set(entry.key, data); err != nil {
					return err
				}
				created = candidate
			}
			if created == nil {
				created = entry.event
			}
			return nil
		} else if !errors.Is(err, badger.ErrKeyNotFound) {
			return err
		}

		head, err := head(txn, chat, origin)
		if err != nil {
			return err
		}
		seq := head + 1
		event, err := build(gen, seq)
		if err != nil {
			return err
		}
		message, err := validateEvent(event)
		if err != nil {
			return err
		}
		if event.GetChatId() != string(chat) ||
			event.GetDeviceId() != string(device) ||
			message.GetSenderId() != string(account) ||
			message.GetId() != messageID ||
			message.GetOriginGen() != gen ||
			message.GetOriginSeq() != seq {
			return errors.New("msglog builder returned a mismatched event")
		}

		data, err := proto.Marshal(event)
		if err != nil {
			return fmt.Errorf("failed to marshal msglog entry: %w", err)
		}
		if err := txn.Set(eventKey(chat, origin, seq), data); err != nil {
			return err
		}
		if err := txn.Set(eventIDKey(message.GetId()), eventKey(chat, origin, seq)); err != nil {
			return err
		}
		if err := txn.Set(headKey(chat, origin), encodeNum(seq)); err != nil {
			return err
		}
		created = event
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create msglog entry: %w", err)
	}
	return created, nil
}

// Event returns the stored chat event of messageID. It returns
// msglog.ErrEventNotFound when the event is absent.
func (h Repo) Event(chat types.GhostID, messageID string) (*protocol.GhostMessagesLog, error) {
	if chat == "" || messageID == "" {
		return nil, msglog.ErrEventNotFound
	}

	var entry logEntry
	err := h.db.View(func(txn *badger.Txn) error {
		var err error
		entry, err = findEvent(txn, chat, messageID)
		return err
	})
	if errors.Is(err, msglog.ErrEventNotFound) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load msglog event: %w", err)
	}
	return entry.event, nil
}

// HaveSet contains exact origin sequences already stored above seen.
type HaveSet map[OriginKey]map[uint64]struct{}

// Has reports whether the origin sequence is in the set.
func (h HaveSet) Has(origin OriginKey, seq uint64) bool {
	seqs, ok := h[origin]
	if !ok {
		return false
	}
	_, ok = seqs[seq]
	return ok
}

// Have returns the origin sequences stored above seen.
func (h Repo) Have(chat types.GhostID, seen map[OriginKey]uint64) (HaveSet, error) {
	if chat == "" {
		return nil, errors.New("chat is empty")
	}

	have := make(HaveSet)
	err := h.db.View(func(txn *badger.Txn) error {
		streams, err := heads(txn, chat)
		if err != nil {
			return err
		}
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for _, stream := range streams {
			after := seen[stream.origin]
			if after >= stream.last {
				continue
			}
			prefix := originEventPrefix(chat, stream.origin)
			start := append(append([]byte(nil), prefix...), encodeNum(after+1)...)
			for it.Seek(start); it.ValidForPrefix(prefix); it.Next() {
				key := it.Item().Key()
				if len(key) != len(prefix)+numWidth {
					return errors.New("msglog key is malformed")
				}
				seq, err := decodeNum(key[len(prefix):])
				if err != nil {
					return err
				}
				if have[stream.origin] == nil {
					have[stream.origin] = make(map[uint64]struct{})
				}
				have[stream.origin][seq] = struct{}{}
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load msglog have set: %w", err)
	}
	return have, nil
}

// Load returns up to limit stored events not covered by seen. have
// skips events already present above seen. Events are read per origin stream.
func (h Repo) Load(
	chat types.GhostID,
	seen map[OriginKey]uint64,
	have HaveSet,
	limit int,
) ([]*protocol.GhostMessagesLog, error) {
	if chat == "" {
		return nil, errors.New("chat is empty")
	}
	limit = normalizeLimit(limit)
	events := make([]*protocol.GhostMessagesLog, 0, limit)

	err := h.db.View(func(txn *badger.Txn) error {
		heads, err := heads(txn, chat)
		if err != nil {
			return err
		}
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for _, head := range heads {
			if len(events) >= limit {
				break
			}
			after := seen[head.origin]
			if after >= head.last {
				continue
			}
			prefix := originEventPrefix(chat, head.origin)
			start := append(append([]byte(nil), prefix...), encodeNum(after+1)...)
			for it.Seek(start); it.ValidForPrefix(prefix) && len(events) < limit; it.Next() {
				key := it.Item().Key()
				if len(key) != len(prefix)+numWidth {
					return errors.New("msglog key is malformed")
				}
				seq, err := decodeNum(key[len(prefix):])
				if err != nil {
					return err
				}
				if have.Has(head.origin, seq) {
					continue
				}
				data, err := it.Item().ValueCopy(nil)
				if err != nil {
					return err
				}
				event := new(protocol.GhostMessagesLog)
				if err := proto.Unmarshal(data, event); err != nil {
					return err
				}
				events = append(events, event)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load msglog entries: %w", err)
	}
	return events, nil
}
