package messages

import (
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/types"
)

const reactionVersionPrefix = "v2:"

// reactionState is the versioned last-writer-wins value of one author's
// reaction. The version is the UUIDv7 id of the reaction control event.
type reactionState struct {
	code    string
	eventID string
}

// SaveReaction stores the latest reaction code from author for msgID. The
// wrapper is for callers that do not carry a reaction control id; synced
// events use SaveReactionEvent with their own UUIDv7 id.
func (h Repo) SaveReaction(msgID string, author types.GhostID, code string) error {
	if code == "" {
		return errors.New("reaction code is empty")
	}
	return h.SaveReactionEvent(msgID, author, code, uuid.NewV7().String())
}

// SaveReactionEvent stores code only when its UUIDv7 event id is newer than the
// stored one. An empty code records a reaction deletion tombstone.
func (h Repo) SaveReactionEvent(msgID string, author types.GhostID, code string, eventID string) error {
	switch {
	case msgID == "":
		return errors.New("message id is empty")
	case author == "":
		return errors.New("sender id is empty")
	case eventID == "":
		return errors.New("reaction event id is empty")
	case code == "" && eventID == "":
		return errors.New("reaction version is empty")
	}

	key := reactKey([]byte(msgID), author)
	return h.db.Update(func(txn *badger.Txn) error {
		current, ok, err := loadReactionState(txn, key)
		if err != nil {
			return err
		}
		next := reactionState{code: code, eventID: eventID}
		if ok && next.eventID <= current.eventID {
			return nil
		}
		return txn.Set(key, encodeReactionState(next))
	})
}

// DeleteReaction removes author's reaction from msgID. The deletion is stored
// as a tombstone so an older reaction event cannot revive it.
func (h Repo) DeleteReaction(msgID string, author types.GhostID) error {
	return h.DeleteReactionEvent(msgID, author, uuid.NewV7().String())
}

// DeleteReactionEvent applies a versioned reaction deletion from sync.
func (h Repo) DeleteReactionEvent(msgID string, author types.GhostID, eventID string) error {
	return h.SaveReactionEvent(msgID, author, "", eventID)
}

// Reaction returns author's current reaction code for msgID.
func (h Repo) Reaction(msgID string, author types.GhostID) (string, bool, error) {
	switch {
	case msgID == "":
		return "", false, errors.New("message id is empty")
	case author == "":
		return "", false, errors.New("sender id is empty")
	}

	var state reactionState
	err := h.db.View(func(txn *badger.Txn) error {
		current, ok, err := loadReactionState(txn, reactKey([]byte(msgID), author))
		if err != nil {
			return err
		}
		if ok {
			state = current
		}
		return nil
	})
	if err != nil {
		return "", false, fmt.Errorf("failed to load reaction: %w", err)
	}
	if state.code == "" {
		return "", false, nil
	}
	return state.code, true, nil
}

func loadReactionState(txn *badger.Txn, key []byte) (reactionState, bool, error) {
	item, err := txn.Get(key)
	if errors.Is(err, badger.ErrKeyNotFound) {
		return reactionState{}, false, nil
	}
	if err != nil {
		return reactionState{}, false, err
	}
	value, err := item.ValueCopy(nil)
	if err != nil {
		return reactionState{}, false, err
	}
	state, err := decodeReactionState(value)
	if err != nil {
		return reactionState{}, false, err
	}
	return state, true, nil
}

func decodeReactionState(value []byte) (reactionState, error) {
	text := string(value)
	if !strings.HasPrefix(text, reactionVersionPrefix) {
		return reactionState{}, errors.New("reaction state has no version")
	}
	parts := strings.SplitN(strings.TrimPrefix(text, reactionVersionPrefix), ":", 2)
	if len(parts) != 2 || parts[0] == "" {
		return reactionState{}, errors.New("reaction state is malformed")
	}
	return reactionState{eventID: parts[0], code: parts[1]}, nil
}

func encodeReactionState(state reactionState) []byte {
	return []byte(reactionVersionPrefix + state.eventID + ":" + state.code)
}

// reactionKeysByMessages returns the reaction keys of the message suffixes.
// The caller deletes them in the same transaction that removes the messages.
func reactionKeysByMessages(txn *badger.Txn, suffixes [][]byte) [][]byte {
	opts := badger.DefaultIteratorOptions
	opts.PrefetchValues = false

	it := txn.NewIterator(opts)
	defer it.Close()

	var keys [][]byte
	for _, suffix := range suffixes {
		id := idFromSuffix(suffix)
		if len(id) == 0 {
			continue
		}
		prefix := reactKeyPrefix(id)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			keys = append(keys, it.Item().KeyCopy(nil))
		}
	}
	return keys
}

// reactionByID collects the reactions of one message. The iterator is reused
// across the message page; every call seeks to the message's reaction prefix.
func reactionByID(it *badger.Iterator, id []byte) (map[types.GhostID]string, error) {
	prefix := reactKeyPrefix(id)

	var reactions map[types.GhostID]string
	for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
		item := it.Item()
		author := item.Key()[len(prefix):]
		if len(author) == 0 {
			continue
		}
		value, err := item.ValueCopy(nil)
		if err != nil {
			return nil, fmt.Errorf("failed to load reaction: %w", err)
		}
		state, err := decodeReactionState(value)
		if err != nil {
			return nil, err
		}
		if state.code == "" {
			continue
		}
		if reactions == nil {
			reactions = make(map[types.GhostID]string)
		}
		reactions[types.GhostID(author)] = state.code
	}
	return reactions, nil
}
