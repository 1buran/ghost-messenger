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

// Delete wipes a stored message. A nil author removes the local copy without
// checking its sender; a non-nil author must match the message sender, so a peer
// can delete only its own messages. ErrNotSent reports a successful deletion
// that needs no remote DELETE; ErrDeleted reports an already deleted message.
func Delete(store deletionStore, msgID string, author *types.GhostID) (Deletion, error) {
	target, err := loadDeleteTarget(store, msgID, author)
	if err != nil {
		return Deletion{}, err
	}

	wiped, err := proto.Marshal(&protocol.GhostMessage{
		Id:        msgID,
		SenderId:  target.GetSenderId(),
		Timestamp: target.GetTimestamp(),
	})
	if err != nil {
		return Deletion{}, fmt.Errorf("failed to marshal deleted message: %w", err)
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

// checkDelete reports whether author may wipe the stored message without
// touching its body. The router uses it before deleting local file data, so a
// foreign DELETE cannot remove files of another peer's message.
func checkDelete(store deletionStore, msgID string, author *types.GhostID) error {
	_, err := loadDeleteTarget(store, msgID, author)
	return err
}

func loadDeleteTarget(store deletionStore, msgID string, author *types.GhostID) (*protocol.GhostMessage, error) {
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
	if err := allowDelete(target, author); err != nil {
		return nil, err
	}
	return target, nil
}

// allowDelete applies the deletion authority and the content policy. The quick
// author check runs first: a nil author is a local-only removal, otherwise the
// requested author must be the message sender.
func allowDelete(msg *protocol.GhostMessage, author *types.GhostID) error {
	if author != nil && msg.SenderID() != *author {
		return ErrSenderMismatch
	}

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
