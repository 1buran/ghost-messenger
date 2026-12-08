package migrations

import (
	"errors"

	"google.golang.org/protobuf/proto"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/types"
)

// MigrateApplyMsglogAcks repairs delivery statuses left as WaitForAck when an
// ACK event was applied before its target message existed.
func MigrateApplyMsglogAcks(store *storage.Storage) error {
	type ack struct {
		target string
		from   types.GhostID
	}
	var acks []ack

	err := store.Database().View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix := []byte("msg:log:")
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			key := it.Item().Key()
			if string(key) == "msg:log:origin:gen" {
				continue
			}
			value, err := it.Item().ValueCopy(nil)
			if err != nil {
				return err
			}
			event := new(protocol.GhostMessagesLog)
			if proto.Unmarshal(value, event) != nil {
				continue
			}
			message := new(protocol.GhostMessage)
			if proto.Unmarshal(event.GetPayload(), message) != nil {
				continue
			}
			if message.GetType() != protocol.GhostMessage_ACK {
				continue
			}
			acks = append(acks, ack{
				target: message.GetText(),
				from:   types.GhostID(message.GetSenderId()),
			})
		}
		return nil
	})
	if err != nil {
		return err
	}

	for _, item := range acks {
		err := store.MarkMessageDelivered([]byte(item.target), item.from)
		if errors.Is(err, messages.ErrNotFound) ||
			errors.Is(err, messages.ErrSenderMismatch) ||
			errors.Is(err, messages.ErrDeleted) {
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}
