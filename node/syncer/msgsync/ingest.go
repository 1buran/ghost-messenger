package msgsync

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/msglog"
	"github.com/1buran/ghost-messenger/protocol"
	storemsglog "github.com/1buran/ghost-messenger/storage/msglog"
	"github.com/1buran/ghost-messenger/types"
)

// Handler applies one verified event to the local projection.
type Handler interface {
	Handle(chat types.GhostID, message *protocol.GhostMessage, payload []byte) error
}

// HistoryNotifier asks the UI to reload one conversation after replication.
type HistoryNotifier interface {
	SyncMessages(peer types.GhostID)
}

// ingest verifies one received event, appends it to the local log and applies
// it to the projection.
func (s *Syncer) ingest(event *protocol.GhostMessagesLog, account types.GhostID) error {
	switch {
	case s.store == nil:
		return errors.New("msglog store is nil")
	case s.devices == nil:
		return errors.New("device registry is nil")
	case s.account == "":
		return errors.New("local account is empty")
	case s.handler == nil:
		return errors.New("projection handler is nil")
	}

	message, peer, origin, err := verifyEvent(event, s.devices, account)
	if err != nil {
		return err
	}
	if err := s.store.AppendWait(event); err != nil {
		return fmt.Errorf("failed to append replicated msglog event: %w", err)
	}
	if err := s.handle(account, peer, message, event.GetPayload()); err != nil {
		// Keep seen behind the event: the projection must be retried. The
		// alternative advances the cursor and permanently loses the update.
		logger.Warn("failed to apply replicated msglog event",
			"chat", event.GetChatId(), "id", message.GetId(), "error", err)
		return fmt.Errorf("failed to apply replicated msglog event: %w", err)
	}
	if _, err := s.store.MoveSeenUp(types.GhostID(event.GetChatId()), origin); err != nil {
		return fmt.Errorf("failed to move replicated msglog seen: %w", err)
	}
	return nil
}

// HandleFor applies an event for a specific local account. It is used by the
// pre-restart bootstrap, where the local service still holds the temporary
// pre-pairing identity.
type accountHandler interface {
	HandleFor(account types.GhostID, chat types.GhostID, message *protocol.GhostMessage, payload []byte) error
}

func (s *Syncer) handle(
	account types.GhostID,
	peer types.GhostID,
	message *protocol.GhostMessage,
	payload []byte,
) error {
	if handler, ok := s.handler.(accountHandler); ok {
		return handler.HandleFor(account, peer, message, payload)
	}
	return s.handler.Handle(peer, message, payload)
}

func verifyEvent(
	event *protocol.GhostMessagesLog,
	devices Devices,
	account types.GhostID,
) (*protocol.GhostMessage, types.GhostID, storemsglog.OriginKey, error) {
	if event == nil {
		return nil, "", storemsglog.OriginKey{}, errors.New("msglog event is nil")
	}
	if event.GetChatId() == "" || event.GetDeviceId() == "" || len(event.GetPayload()) == 0 || len(event.GetSign()) == 0 {
		return nil, "", storemsglog.OriginKey{}, errors.New("msglog event is incomplete")
	}

	a, b, ok := domain.DirectChatAccounts(types.GhostID(event.GetChatId()))
	if !ok {
		return nil, "", storemsglog.OriginKey{}, errors.New("msglog chat is not a direct chat")
	}
	if account != a && account != b {
		return nil, "", storemsglog.OriginKey{}, errors.New("local account is not a chat participant")
	}

	entry, ok, err := devices.Verified(types.PeerID(event.GetDeviceId()))
	if err != nil {
		return nil, "", storemsglog.OriginKey{}, err
	}
	if !ok || (entry.AccountID != a && entry.AccountID != b) {
		return nil, "", storemsglog.OriginKey{}, ErrUnauthorized
	}
	if entry.DevicePub == nil {
		return nil, "", storemsglog.OriginKey{}, errors.New("device public key is nil")
	}
	valid, err := entry.DevicePub.Verify(event.GetPayload(), event.GetSign())
	if err != nil || !valid {
		return nil, "", storemsglog.OriginKey{}, errors.New("msglog signature is invalid")
	}

	message := new(protocol.GhostMessage)
	if err := proto.Unmarshal(event.GetPayload(), message); err != nil {
		return nil, "", storemsglog.OriginKey{}, fmt.Errorf("failed to unmarshal msglog payload: %w", err)
	}
	if !domain.IsUUID(message.GetId()) || message.GetSenderId() == "" {
		return nil, "", storemsglog.OriginKey{}, errors.New("msglog payload is not a chat message")
	}
	if message.GetSenderId() != string(entry.AccountID) {
		return nil, "", storemsglog.OriginKey{}, errors.New("msglog sender does not match the device account")
	}
	if !msglog.IsLoggable(message.GetType()) || message.GetOriginGen() == 0 || message.GetOriginSeq() == 0 {
		return nil, "", storemsglog.OriginKey{}, errors.New("msglog payload is not a published loggable message")
	}

	peer := a
	if peer == account {
		peer = b
	}
	origin := storemsglog.OriginKey{
		Account: entry.AccountID,
		Device:  entry.DeviceID,
		Gen:     message.GetOriginGen(),
	}
	return message, peer, origin, nil
}
