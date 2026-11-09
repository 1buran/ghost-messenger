package messages

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/types"
)

// SaveReaction stores the latest reaction code from author for msgID.
func (h Repo) SaveReaction(msgID string, author types.GhostID, code string) error {
	switch {
	case msgID == "":
		return errors.New("message id is empty")
	case author == "":
		return errors.New("sender id is empty")
	case code == "":
		return errors.New("reaction code is empty")
	}

	key := reactKey([]byte(msgID), author)
	if err := h.db.Update(func(txn *badger.Txn) error {
		return txn.Set(key, []byte(code))
	}); err != nil {
		return fmt.Errorf("failed to save reaction: %w", err)
	}
	return nil
}

// Reaction returns author's current reaction code for msgID.
func (h Repo) Reaction(msgID string, author types.GhostID) (string, bool, error) {
	switch {
	case msgID == "":
		return "", false, errors.New("message id is empty")
	case author == "":
		return "", false, errors.New("sender id is empty")
	}

	var code []byte
	err := h.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get(reactKey([]byte(msgID), author))
		if errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		code, err = item.ValueCopy(nil)
		return err
	})
	if err != nil {
		return "", false, fmt.Errorf("failed to load reaction: %w", err)
	}
	if len(code) == 0 {
		return "", false, nil
	}
	return string(code), true, nil
}

// DeleteReaction removes author's reaction from msgID. A missing key is not an
// error.
func (h Repo) DeleteReaction(msgID string, author types.GhostID) error {
	switch {
	case msgID == "":
		return errors.New("message id is empty")
	case author == "":
		return errors.New("sender id is empty")
	}

	key := reactKey([]byte(msgID), author)
	if err := h.db.Update(func(txn *badger.Txn) error {
		return txn.Delete(key)
	}); err != nil {
		return fmt.Errorf("failed to delete reaction: %w", err)
	}
	return nil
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
		code, err := item.ValueCopy(nil)
		if err != nil {
			return nil, fmt.Errorf("failed to load reaction: %w", err)
		}
		if len(code) == 0 {
			continue
		}
		if reactions == nil {
			reactions = make(map[types.GhostID]string)
		}
		reactions[types.GhostID(author)] = string(code)
	}
	return reactions, nil
}
