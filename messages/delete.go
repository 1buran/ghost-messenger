package messages

import (
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// deletionStore loads and wipes stored messages.
type deletionStore interface {
	RawMessage(id []byte) ([]byte, error)
	MarkMessageDeleted(id, data []byte) error
}

// Deletion is the message identity kept after its payload is wiped. It lets the
// caller render the deleted row in place without reloading the history.
type Deletion struct {
	MessageID string
	SenderID  types.GhostID
	Timestamp time.Time
}

// Delete wipes a stored message. Any participant of a direct chat may delete
// any message in it; the caller authorizes the request and checks the chat.
// ErrNotSent reports a successful deletion that needs no remote DELETE (the
// message never left the outgoing queue); ErrDeleted reports an already deleted
// message.
func Delete(store deletionStore, msgID string) (Deletion, error) {
	target, err := loadDeleteTarget(store, msgID)
	if err != nil {
		return Deletion{}, err
	}

	wiped, err := wipedMessage(msgID, target.GetSenderId(), target.GetTimestamp())
	if err != nil {
		return Deletion{}, err
	}

	deletion := Deletion{
		MessageID: msgID,
		SenderID:  target.SenderID(),
		Timestamp: time.Unix(target.GetTimestamp(), 0),
	}
	if err := store.MarkMessageDeleted([]byte(msgID), wiped); err != nil {
		return deletion, err
	}
	return deletion, nil
}

// wipedMessage keeps only the identity of a deleted message so its content
// cannot be restored.
func wipedMessage(id, senderID string, timestamp int64) ([]byte, error) {
	data, err := proto.Marshal(&protocol.GhostMessage{
		Id:        id,
		SenderId:  senderID,
		Timestamp: timestamp,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal deleted message: %w", err)
	}
	return data, nil
}

// checkDelete reports whether the stored message can be wiped without touching
// its body. The router uses it before deleting local file data, so a DELETE of
// a control message cannot remove files.
func checkDelete(store deletionStore, msgID string) error {
	_, err := loadDeleteTarget(store, msgID)
	return err
}

func loadDeleteTarget(store deletionStore, msgID string) (*protocol.GhostMessage, error) {
	if store == nil {
		return nil, errors.New("message store is nil")
	}
	if !domain.IsUUID(msgID) {
		return nil, errors.New("message id is invalid")
	}

	body, err := store.RawMessage([]byte(msgID))
	switch {
	case errors.Is(err, ErrDeleted):
		return nil, ErrDeleted
	case err != nil:
		return nil, fmt.Errorf("failed to load deleted message: %w", err)
	}

	target := new(protocol.GhostMessage)
	if err := proto.Unmarshal(body, target); err != nil {
		return nil, fmt.Errorf("failed to decode deleted message: %w", err)
	}
	if err := allowDelete(target); err != nil {
		return nil, err
	}
	return target, nil
}

// allowDelete applies the content policy: control messages cannot be deleted.
func allowDelete(msg *protocol.GhostMessage) error {
	switch msg.GetType() {
	case protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_FORWARD,
		protocol.GhostMessage_FILE:
		return nil
	default:
		return fmt.Errorf("message type %s cannot be deleted", msg.GetType())
	}
}
