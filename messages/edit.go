package messages

import (
	"errors"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// maxEditPayload bounds the replacement carried by one edit. The client uploads
// images up to 5 MiB, so 8 MiB leaves room for the envelope and still keeps a
// malicious peer from nesting an unbounded body.
const maxEditPayload = 8 << 20

// editStore loads a stored message and replaces its payload.
type editStore interface {
	Message(id []byte) (Message, error)
	MarkMessageEdited(id, data []byte) error
}

// Edit replaces the payload of a stored message. author must match the message
// sender, so the local user and a peer can edit only their own messages. The
// edited message keeps the original ID, sender and timestamp; its payload is
// replaced wholesale, so a TEXT message may become an IMAGE or a FORWARD.
// ErrNotSent reports a successful edit that needs no remote EDIT: the message
// is incoming or never left the outgoing queue. ErrDeleted reports an already
// deleted message.
func Edit(store editStore, msgID string, replacement *protocol.GhostMessage, author types.GhostID) (Message, error) {
	if store == nil {
		return Message{}, errors.New("message store is nil")
	}
	if !domain.IsUUID(msgID) {
		return Message{}, errors.New("message id is invalid")
	}
	if err := validEdit(replacement); err != nil {
		return Message{}, err
	}

	target, err := store.Message([]byte(msgID))
	switch {
	case errors.Is(err, ErrDeleted):
		return Message{}, ErrDeleted
	case err != nil:
		return Message{}, fmt.Errorf("failed to load edited message: %w", err)
	}

	original := new(protocol.GhostMessage)
	if err := proto.Unmarshal(target.Data, original); err != nil {
		return Message{}, fmt.Errorf("failed to decode edited message: %w", err)
	}
	if err := allowEdit(original, author); err != nil {
		return Message{}, err
	}

	edited, err := proto.Marshal(replacementMessage(msgID, original, replacement))
	if err != nil {
		return Message{}, fmt.Errorf("failed to marshal edited message: %w", err)
	}

	switch err = store.MarkMessageEdited([]byte(msgID), edited); {
	case err == nil:
		target.Status = Redacted
	case errors.Is(err, ErrNotSent):
		// An incoming message needs no remote EDIT. An outgoing message that
		// never left the queue stays queued and is sent with the edited body.
		if target.Direction == Incoming {
			target.Status = Redacted
		}
	default:
		return target, err
	}
	target.Data = edited
	return target, err
}

// EditPayload validates and marshals the content-only replacement carried in
// the blob of an EDIT. The original ID, sender and timestamp stay in the stored
// message and are restored by the recipient.
func EditPayload(replacement *protocol.GhostMessage) ([]byte, error) {
	if err := validEdit(replacement); err != nil {
		return nil, err
	}
	payload, err := proto.Marshal(contentOnly(replacement))
	if err != nil {
		return nil, fmt.Errorf("failed to marshal edit payload: %w", err)
	}
	return payload, nil
}

// EditContent decodes and validates the replacement payload carried by EDIT.
// The identity fields of the inner message are ignored: the recipient keeps the
// original ID, sender and timestamp.
func EditContent(blob []byte) (*protocol.GhostMessage, error) {
	switch {
	case len(blob) == 0:
		return nil, errors.New("edit content is empty")
	case len(blob) > maxEditPayload:
		return nil, fmt.Errorf("edit content is too large: %d bytes", len(blob))
	}

	inner := new(protocol.GhostMessage)
	if err := proto.Unmarshal(blob, inner); err != nil {
		return nil, fmt.Errorf("failed to unmarshal edit content: %w", err)
	}
	if err := validEdit(inner); err != nil {
		return nil, err
	}
	return contentOnly(inner), nil
}

// validEdit reports whether replacement can become the payload of a message.
func validEdit(replacement *protocol.GhostMessage) error {
	if replacement == nil {
		return errors.New("edit payload is nil")
	}
	if len(replacement.GetBlob()) > maxEditPayload {
		return fmt.Errorf("edit payload is too large: %d bytes", len(replacement.GetBlob()))
	}

	switch replacement.GetType() {
	case protocol.GhostMessage_TEXT, protocol.GhostMessage_HTML:
		if strings.TrimSpace(replacement.GetText()) == "" {
			return errors.New("edit text is empty")
		}
	case protocol.GhostMessage_IMAGE:
		if len(replacement.GetBlob()) == 0 {
			return errors.New("edit image is empty")
		}
	case protocol.GhostMessage_FORWARD:
		if _, err := ForwardInner(replacement.GetBlob()); err != nil {
			return fmt.Errorf("invalid edit forward: %w", err)
		}
	default:
		return fmt.Errorf("message type %s cannot be edited", replacement.GetType())
	}
	return nil
}

// allowEdit applies the edit authority and the content policy. The author must
// be the message sender: a local edit passes the local Ghost ID, an incoming
// EDIT passes the peer ID from its envelope.
func allowEdit(msg *protocol.GhostMessage, author types.GhostID) error {
	if msg.SenderID() != author {
		return ErrSenderMismatch
	}

	switch msg.GetType() {
	case protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_FORWARD:
		return nil
	default:
		return fmt.Errorf("message type %s cannot be edited", msg.GetType())
	}
}

// replacementMessage builds the stored body of an edited message: the content
// comes from the replacement, the ID from the stored key, and the sender and
// timestamp from the original.
func replacementMessage(msgID string, original, replacement *protocol.GhostMessage) *protocol.GhostMessage {
	return &protocol.GhostMessage{
		Type:      replacement.GetType(),
		Id:        msgID,
		SenderId:  original.GetSenderId(),
		Text:      replacement.GetText(),
		Timestamp: original.GetTimestamp(),
		Blob:      replacement.GetBlob(),
	}
}
