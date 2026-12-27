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
	SaveDeletedMessage(peer types.GhostID, id, data []byte, direction Direction) error
	SaveEditControl(editID, target string) error
	EditControlTarget(editID string) (string, error)
	Reaction(msgID string, from types.GhostID) (string, bool, error)
}

// StateNotifier publishes synced changes to rows already present in the UI.
// Only state mutations belong here: EDIT, DELETE, REACTION, REACTION_DELETE,
// ACK and EDIT_ACK. New messages do not: they append history and must keep the
// cursor-based Sync-Messages/history-updates path, otherwise the second append
// path would duplicate rows, bypass history ordering and ignore unread state.
type StateNotifier interface {
	SyncedEdit(peer types.GhostID, message Message)
	SyncedDelete(peer types.GhostID, messageID string, ts time.Time, outgoing bool)
	SyncedReaction(peer types.GhostID, messageID, from, code string)
	SyncedReactionDelete(peer types.GhostID, messageID, from string)
	SyncedAck(messageID string)
}

// MsglogHandler applies synced msglog events to the local projection without
// unread markers or ACKs. StateNotifier is optional and is used to refresh
// already-open chats with the same OOB frames as direct transport events.
type MsglogHandler struct {
	store    projectionStore
	local    types.GhostID
	notifier StateNotifier
}

// NewMsglogHandler returns a handler for the local account.
func NewMsglogHandler(
	store projectionStore,
	local types.GhostID,
	notifier StateNotifier,
) (*MsglogHandler, error) {
	switch {
	case store == nil:
		return nil, errors.New("message store is nil")
	case local == "":
		return nil, errors.New("local account is empty")
	case notifier == nil:
		return nil, errors.New("state notifier is nil")
	}
	return &MsglogHandler{store: store, local: local, notifier: notifier}, nil
}

// Handle applies one synced message event for the configured local account.
func (h *MsglogHandler) Handle(
	chat types.GhostID,
	message *protocol.GhostMessage,
	payload []byte,
) error {
	return h.HandleFor(h.local, chat, message, payload)
}

// HandleFor applies one synced message event for an explicit local account.
// The pre-restart bootstrap uses it before the service is recreated with the
// newly joined account.
func (h *MsglogHandler) HandleFor(
	local types.GhostID,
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
		return h.handleSave(local, chat, message, payload, sender)
	case protocol.GhostMessage_EDIT:
		return h.handleEdit(chat, message, sender)
	case protocol.GhostMessage_DELETE:
		return h.handleDelete(chat, message)
	case protocol.GhostMessage_REACTION:
		return h.handleReaction(chat, message, sender)
	case protocol.GhostMessage_REACTION_DELETE:
		return h.handleReactionDelete(chat, message, sender)
	case protocol.GhostMessage_ACK:
		return h.handleAck(message, sender)
	case protocol.GhostMessage_EDIT_ACK:
		return h.handleEditAck(message, sender)
	default:
		return fmt.Errorf("message type %s cannot be applied", message.GetType())
	}
}

func (h *MsglogHandler) handleSave(
	local types.GhostID,
	chat types.GhostID,
	message *protocol.GhostMessage,
	payload []byte,
	sender types.GhostID,
) error {
	// New history rows intentionally bypass StateNotifier. They append to the
	// feed and are delivered through the cursor-based Sync-Messages path, which
	// owns ordering, pagination and unread state. StateNotifier is only for
	// mutating rows that are already rendered.
	if len(payload) == 0 {
		return errors.New("synced message payload is empty")
	}
	status, direction := Received, Incoming
	if sender == local {
		status, direction = WaitForAck, Outgoing
	}
	var err error
	if sender == local {
		_, err = h.store.SaveSyncedMessage(
			chat, []byte(message.GetId()), payload, status, direction,
		)
	} else {
		_, err = h.store.SaveMessage(chat, []byte(message.GetId()), payload, status, direction)
	}
	if errors.Is(err, ErrDeleted) {
		wiped, merr := wipedMessage(message.GetId(), message.GetSenderId(), message.GetTimestamp())
		if merr != nil {
			return fmt.Errorf("failed to prepare deleted synced message: %w", merr)
		}
		serr := h.store.SaveDeletedMessage(chat, []byte(message.GetId()), wiped, direction)
		if serr != nil && !errors.Is(serr, ErrDuplicate) {
			return fmt.Errorf("failed to save deleted synced message: %w", serr)
		}
		err = nil
	}
	if err != nil && !errors.Is(err, ErrDuplicate) {
		return fmt.Errorf("failed to save synced message: %w", err)
	}
	if err := h.store.ApplyDeferredMessageAcks([]byte(message.GetId())); err != nil {
		return fmt.Errorf("failed to apply deferred acks: %w", err)
	}
	return nil
}

func (h *MsglogHandler) handleEdit(chat types.GhostID, message *protocol.GhostMessage, sender types.GhostID) error {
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
	edited, err := Edit(h.store, target, replacement, sender)
	if errors.Is(err, ErrDeleted) || errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil && !errors.Is(err, ErrNotSent) {
		return fmt.Errorf("failed to apply synced edit: %w", err)
	}
	if err := h.store.SaveEditControl(message.GetId(), target); err != nil {
		return fmt.Errorf("failed to save edit control: %w", err)
	}
	h.notifier.SyncedEdit(chat, edited)
	if err == nil {
		if err := h.store.SetEditVersion([]byte(target), message.GetId()); err != nil {
			return fmt.Errorf("failed to save edit version: %w", err)
		}
	}
	return nil
}

func (h *MsglogHandler) handleDelete(chat types.GhostID, message *protocol.GhostMessage) error {
	target := message.GetText()
	if !domain.IsUUID(target) {
		return errors.New("delete target is invalid")
	}
	stored, err := h.store.Message([]byte(target))
	switch {
	case err == nil && stored.Peer != chat:
		return nil
	case err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrDeleted):
		return fmt.Errorf("failed to load delete target: %w", err)
	}
	deletion, err := Delete(h.store, target)
	if errors.Is(err, ErrNotFound) {
		if err := h.store.DeferMessageDelete([]byte(target)); err != nil {
			return fmt.Errorf("failed to defer synced delete: %w", err)
		}
		return nil
	}
	if errors.Is(err, ErrDeleted) {
		return nil
	}
	if err != nil && !errors.Is(err, ErrNotSent) {
		return fmt.Errorf("failed to apply synced delete: %w", err)
	}
	h.notifier.SyncedDelete(chat, deletion.MessageID, deletion.Timestamp, deletion.SenderID == h.local)
	return nil
}

func (h *MsglogHandler) handleReaction(chat types.GhostID, message *protocol.GhostMessage, sender types.GhostID) error {
	msgID := message.GetText()
	code := string(message.GetBlob())
	if !domain.IsUUID(msgID) || !domain.IsReactionCode(code) {
		return errors.New("synced reaction is invalid")
	}
	if err := h.store.SaveReactionEvent(msgID, sender, code, message.GetId()); err != nil {
		return fmt.Errorf("failed to apply synced reaction: %w", err)
	}
	current, ok, err := h.store.Reaction(msgID, sender)
	if err != nil {
		return fmt.Errorf("failed to load synced reaction: %w", err)
	}
	if ok && current == code {
		h.notifier.SyncedReaction(chat, msgID, string(sender), code)
	}
	return nil
}

func (h *MsglogHandler) handleReactionDelete(chat types.GhostID, message *protocol.GhostMessage, sender types.GhostID) error {
	msgID := message.GetText()
	if !domain.IsUUID(msgID) {
		return errors.New("synced reaction target is invalid")
	}
	if err := h.store.DeleteReactionEvent(msgID, sender, message.GetId()); err != nil {
		return fmt.Errorf("failed to apply synced reaction delete: %w", err)
	}
	_, ok, err := h.store.Reaction(msgID, sender)
	if err != nil {
		return fmt.Errorf("failed to load synced reaction: %w", err)
	}
	if !ok {
		h.notifier.SyncedReactionDelete(chat, msgID, string(sender))
	}
	return nil
}

func (h *MsglogHandler) handleAck(message *protocol.GhostMessage, sender types.GhostID) error {
	// ACK mutates an existing outgoing row, so it uses the same OOB state path
	// as EDIT and DELETE instead of waiting for history-updates.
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
	h.notifier.SyncedAck(msgID)
	return nil
}

func (h *MsglogHandler) handleEditAck(message *protocol.GhostMessage, sender types.GhostID) error {
	editID := message.GetText()
	if !domain.IsUUID(editID) {
		return errors.New("synced edit ack target is invalid")
	}
	_ = h.store.MarkMessageDelivered([]byte(editID), sender)

	target, err := h.store.EditControlTarget(editID)
	if errors.Is(err, ErrNotFound) {
		// The originating device has the EDIT control as a projection row;
		// other account devices rely on the synced edit-control mapping.
		raw, rawErr := h.store.RawMessage([]byte(editID))
		if errors.Is(rawErr, ErrNotFound) || errors.Is(rawErr, ErrDeleted) {
			return nil
		}
		if rawErr != nil {
			return fmt.Errorf("failed to load synced edit control: %w", rawErr)
		}
		control := new(protocol.GhostMessage)
		if unmarErr := proto.Unmarshal(raw, control); unmarErr != nil {
			return fmt.Errorf("failed to decode synced edit control: %w", unmarErr)
		}
		target = control.GetText()
		if control.GetType() != protocol.GhostMessage_EDIT || !domain.IsUUID(target) {
			return errors.New("synced edit control is invalid")
		}
	} else if err != nil {
		return fmt.Errorf("failed to load synced edit target: %w", err)
	}
	err = h.store.MarkEditDelivered([]byte(target), sender)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrSenderMismatch) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to mark synced edit delivered: %w", err)
	}
	h.notifier.SyncedAck(target)
	return nil
}
