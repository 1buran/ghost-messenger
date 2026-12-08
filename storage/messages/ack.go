package messages

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// DeferAck stores an ACK that arrived before its target message. The entry is
// removed when the target is saved and ApplyDeferredAcks can mark it delivered.
func (h Repo) DeferAck(id []byte, from types.GhostID) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}
	if from == "" {
		return errors.New("ack sender is empty")
	}
	return h.db.Update(func(txn *badger.Txn) error {
		return txn.Set(syncAckKey(id, from), nil)
	})
}

// ApplyDeferredAcks applies every deferred ACK for id. A target that is still
// absent leaves its entries in place so a later save can retry them.
func (h Repo) ApplyDeferredAcks(id []byte) error {
	if len(id) == 0 {
		return errors.New("message id is empty")
	}

	var senders []types.GhostID
	err := h.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = false
		it := txn.NewIterator(opts)
		defer it.Close()

		prefix := syncAckPrefixFor(id)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			key := it.Item().Key()
			from := types.GhostID(key[len(prefix):])
			if from != "" {
				senders = append(senders, from)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to load deferred acks: %w", err)
	}

	applied := make([]types.GhostID, 0, len(senders))
	for _, from := range senders {
		if err := h.MarkDelivered(id, from); err != nil {
			if errors.Is(err, msg.ErrNotFound) {
				return nil
			}
			if errors.Is(err, msg.ErrSenderMismatch) {
				continue
			}
			return fmt.Errorf("failed to apply deferred ack: %w", err)
		}
		applied = append(applied, from)
	}
	if len(applied) == 0 {
		return nil
	}

	err = h.db.Update(func(txn *badger.Txn) error {
		for _, from := range applied {
			if err := txn.Delete(syncAckKey(id, from)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to clear deferred acks: %w", err)
	}
	return nil
}
