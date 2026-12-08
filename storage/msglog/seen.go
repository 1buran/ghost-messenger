package msglog

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/types"
)

const seenKeyPrefix = "sync:seen:"

// seenRepo owns the sync:seen: keys.
type seenRepo struct {
	db *badger.DB
}

// OriginKey identifies one author stream of a chat msglog.
type OriginKey struct {
	Account types.GhostID
	Device  types.PeerID
	Gen     uint64
}

// vector returns the contiguous origin sequences known for chat.
func (r seenRepo) vector(chat types.GhostID) (map[OriginKey]uint64, error) {
	if chat == "" {
		return nil, errors.New("chat is empty")
	}

	prefix := seenPrefix(chat)
	seen := make(map[OriginKey]uint64)
	err := r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			origin, err := parseSeenKey(it.Item().Key(), prefix)
			if err != nil {
				return err
			}
			value, err := it.Item().ValueCopy(nil)
			if err != nil {
				return err
			}
			seq, err := decodeNum(value)
			if err != nil {
				return err
			}
			if seq == 0 {
				return errors.New("seen sequence is zero")
			}
			seen[origin] = seq
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load seen vector: %w", err)
	}
	return seen, nil
}

// seq returns the contiguous origin sequence known for one origin. A zero
// value means that the origin was not seen.
func (r seenRepo) seq(chat types.GhostID, origin OriginKey) (uint64, error) {
	if err := validateOrigin(chat, origin); err != nil {
		return 0, err
	}

	var seq uint64
	err := r.db.View(func(txn *badger.Txn) error {
		var err error
		seq, err = loadSeen(txn, chat, origin)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("failed to load seen sequence: %w", err)
	}
	return seq, nil
}

// moveUp advances the contiguous origin sequence over appended events.
func (r seenRepo) moveUp(chat types.GhostID, origin OriginKey) (uint64, error) {
	if err := validateOrigin(chat, origin); err != nil {
		return 0, err
	}

	var current uint64
	err := r.db.Update(func(txn *badger.Txn) error {
		before, err := loadSeen(txn, chat, origin)
		if err != nil {
			return err
		}
		current = before

		prefix := originEventPrefix(chat, origin)
		start := append(append([]byte(nil), prefix...), encodeNum(current+1)...)
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()
		for it.Seek(start); it.ValidForPrefix(prefix); it.Next() {
			key := it.Item().Key()
			if len(key) != len(prefix)+numWidth {
				return errors.New("msglog key is malformed")
			}
			seq, err := decodeNum(key[len(prefix):])
			if err != nil {
				return err
			}
			if seq != current+1 {
				break
			}
			current = seq
		}
		if current == before {
			return nil
		}
		return txn.Set(seenKey(chat, origin), encodeNum(current))
	})
	if err != nil {
		return 0, fmt.Errorf("failed to move seen sequence up: %w", err)
	}
	return current, nil
}

// set stores the contiguous origin sequence known for one origin.
func (r seenRepo) set(chat types.GhostID, origin OriginKey, seq uint64) error {
	if err := validateOrigin(chat, origin); err != nil {
		return err
	}
	if seq == 0 {
		return errors.New("seen sequence is zero")
	}
	if err := r.db.Update(func(txn *badger.Txn) error {
		return txn.Set(seenKey(chat, origin), encodeNum(seq))
	}); err != nil {
		return fmt.Errorf("failed to save seen sequence: %w", err)
	}
	return nil
}
