package messages

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// projectionStore is the materialized message state changed by synced events.
type deliveryStore interface {
	MarkMessageDelivered(id []byte, from types.GhostID) error
	MarkEditDelivered(id []byte, from types.GhostID) error
	DeferMessageAck(id []byte, from types.GhostID) error
	ApplyDeferredMessageAcks(id []byte) error
	DeferMessageDelete(id []byte) error
	EditVersion(id []byte) (string, bool, error)
	SetEditVersion(id []byte, eventID string) error
}

type syncedStore interface {
	SaveSyncedMessage(
		peer types.GhostID,
		id, data []byte,
		status Status,
		direction Direction,
	) ([]byte, error)
}

type projectionStore interface {
	messageStore
	editStore
	deletionStore
	reactionStore
	deliveryStore
	syncedStore
}

// MsglogHandler applies synced msglog events to the local projection without UI
// notifications, unread markers or ACKs.
type MsglogHandler struct {
	store projectionStore
	local types.GhostID
}

// NewMsglogHandler returns a handler for the local account.
func NewMsglogHandler(store projectionStore, local types.GhostID) (*MsglogHandler, error) {
	switch {
	case store == nil:
		return nil, errors.New("message store is nil")
	case local == "":
		return nil, errors.New("local account is empty")
	}
	return &MsglogHandler{store: store, local: local}, nil
}

// Handle applies one synced message event.
func (h *MsglogHandler) Handle(
	chat types.GhostID,
	message *protocol.GhostMessage,
	payload []byte,
) error {
	switch {
	case message == nil:
		return errors.New("message is nil")
	case chat == "":
		return errors.New("chat is empty")
	}
	sender := message.SenderID()
	if sender == "" {
		return errors.New("message sender is empty")
	}

	switch message.GetType() {
	case protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_FORWARD,
		protocol.GhostMessage_FILE:
		return h.handleSave(chat, message, payload, sender)
	case protocol.GhostMessage_EDIT:
		return h.handleEdit(message, sender)
	case protocol.GhostMessage_DELETE:
		return h.handleDelete(message, sender)
	case protocol.GhostMessage_REACTION:
		return h.handleReaction(message, sender)
	case protocol.GhostMessage_REACTION_DELETE:
		return h.handleReactionDelete(message, sender)
	case protocol.GhostMessage_ACK:
		return h.handleAck(message, sender)
	case protocol.GhostMessage_EDIT_ACK:
		return h.handleEditAck(message, sender)
	default:
		return fmt.Errorf("message type %s cannot be applied", message.GetType())
	}
}

func (h *MsglogHandler) handleSave(
	chat types.GhostID,
	message *protocol.GhostMessage,
	payload []byte,
	sender types.GhostID,
) error {
	if len(payload) == 0 {
		return errors.New("synced message payload is empty")
	}
	status, direction := Received, Incoming
	if sender == h.local {
		status, direction = WaitForAck, Outgoing
	}
	var err error
	if sender == h.local {
		_, err = h.store.SaveSyncedMessage(
			chat, []byte(message.GetId()), payload, status, direction,
		)
	} else {
		_, err = h.store.SaveMessage(chat, []byte(message.GetId()), payload, status, direction)
	}
	if err != nil && !errors.Is(err, ErrDuplicate) && !errors.Is(err, ErrDeleted) {
		return fmt.Errorf("failed to save synced message: %w", err)
	}
	if err := h.store.ApplyDeferredMessageAcks([]byte(message.GetId())); err != nil {
		return fmt.Errorf("failed to apply deferred acks: %w", err)
	}
	return nil
}

func (h *MsglogHandler) handleEdit(message *protocol.GhostMessage, sender types.GhostID) error {
	if !domain.IsUUID(message.GetText()) {
		return errors.New("edit target is invalid")
	}
	replacement, err := EditContent(message.GetBlob())
	if err != nil {
		return err
	}
	target := message.GetText()
	storedEvent, exists, err := h.store.EditVersion([]byte(target))
	if err != nil {
		return fmt.Errorf("failed to load edit version: %w", err)
	}
	if exists && message.GetId() <= storedEvent {
		return nil
	}
	_, err = Edit(h.store, target, replacement, sender)
	if errors.Is(err, ErrDeleted) || errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to apply synced edit: %w", err)
	}
	if err := h.store.SetEditVersion([]byte(target), message.GetId()); err != nil {
		return fmt.Errorf("failed to save edit version: %w", err)
	}
	return nil
}

func (h *MsglogHandler) handleDelete(message *protocol.GhostMessage, sender types.GhostID) error {
	if !domain.IsUUID(message.GetText()) {
		return errors.New("delete target is invalid")
	}
	_, err := Delete(h.store, message.GetText(), &sender)
	if errors.Is(err, ErrNotFound) {
		if err := h.store.DeferMessageDelete([]byte(message.GetText())); err != nil {
			return fmt.Errorf("failed to defer synced delete: %w", err)
		}
		return nil
	}
	if errors.Is(err, ErrDeleted) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to apply synced delete: %w", err)
	}
	return nil
}

func (h *MsglogHandler) handleReaction(message *protocol.GhostMessage, sender types.GhostID) error {
	msgID := message.GetText()
	code := string(message.GetBlob())
	if !domain.IsUUID(msgID) || !domain.IsReactionCode(code) {
		return errors.New("synced reaction is invalid")
	}
	if err := h.store.SaveReactionEvent(msgID, sender, code, message.GetId()); err != nil {
		return fmt.Errorf("failed to apply synced reaction: %w", err)
	}
	return nil
}

func (h *MsglogHandler) handleReactionDelete(message *protocol.GhostMessage, sender types.GhostID) error {
	msgID := message.GetText()
	if !domain.IsUUID(msgID) {
		return errors.New("synced reaction target is invalid")
	}
	if err := h.store.DeleteReactionEvent(msgID, sender, message.GetId()); err != nil {
		return fmt.Errorf("failed to apply synced reaction delete: %w", err)
	}
	return nil
}

func (h *MsglogHandler) handleAck(message *protocol.GhostMessage, sender types.GhostID) error {
	msgID := message.GetText()
	if !domain.IsUUID(msgID) {
		return errors.New("synced ack target is invalid")
	}
	err := h.store.MarkMessageDelivered([]byte(msgID), sender)
	if errors.Is(err, ErrNotFound) {
		if err := h.store.DeferMessageAck([]byte(msgID), sender); err != nil {
			return fmt.Errorf("failed to defer synced ack: %w", err)
		}
		return nil
	}
	if errors.Is(err, ErrSenderMismatch) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to mark synced message delivered: %w", err)
	}
	return nil
}

func (h *MsglogHandler) handleEditAck(message *protocol.GhostMessage, sender types.GhostID) error {
	editID := message.GetText()
	if !domain.IsUUID(editID) {
		return errors.New("synced edit ack target is invalid")
	}
	_ = h.store.MarkMessageDelivered([]byte(editID), sender)

	raw, err := h.store.RawMessage([]byte(editID))
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrDeleted) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to load synced edit control: %w", err)
	}
	control := new(protocol.GhostMessage)
	if err := proto.Unmarshal(raw, control); err != nil {
		return fmt.Errorf("failed to decode synced edit control: %w", err)
	}
	target := control.GetText()
	if control.GetType() != protocol.GhostMessage_EDIT || !domain.IsUUID(target) {
		return errors.New("synced edit control is invalid")
	}
	err = h.store.MarkEditDelivered([]byte(target), sender)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrSenderMismatch) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to mark synced edit delivered: %w", err)
	}
	return nil
}
