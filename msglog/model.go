// Package msglog defines the append-only message event log used for sync.
package msglog

import (
	"errors"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// ErrEventNotFound is returned when a log event is not stored.
var ErrEventNotFound = errors.New("msglog event not found")

var logger = logging.New("msglog")

// Builder builds a signed log event for an allocated origin sequence.
type Builder func(gen, seq uint64) (*protocol.GhostMessagesLog, error)

// eventStore appends immutable events to the log.
type eventStore interface {
	Append(event *protocol.GhostMessagesLog) error
}

// Model writes incoming events to the append-only log.
type Model struct {
	store   eventStore
	account types.GhostID
}

// NewModel returns a Model backed by store.
func NewModel(store eventStore, account types.GhostID) (*Model, error) {
	if store == nil {
		return nil, errors.New("msglog store is nil")
	}
	if account == "" {
		return nil, errors.New("msglog account is empty")
	}
	return &Model{store: store, account: account}, nil
}

// Update implements core.Model.
func (m *Model) Update(msg core.Msg) core.Effect {
	in, ok := msg.(*protocol.Incoming)
	if !ok || in == nil || in.Message == nil {
		return nil
	}
	if !IsLoggable(in.Message.GetType()) {
		return nil
	}
	if in.Message.GetOriginGen() == 0 || in.Message.GetOriginSeq() == 0 {
		// Legacy or unpublished messages have no origin coordinates and cannot
		// participate in the sync log.
		return nil
	}

	chat := domain.DirectChatID(m.account, in.Message.SenderID())
	if chat == "" {
		return nil
	}
	event := &protocol.GhostMessagesLog{
		ChatId:   string(chat),
		DeviceId: in.Peer.String(),
		Payload:  append([]byte(nil), in.Payload...),
		Sign:     append([]byte(nil), in.Sign...),
	}
	return func() core.Msg {
		if err := m.store.Append(event); err != nil {
			logger.Warn("failed to append incoming msglog event", "peer", event.GetChatId(), "error", err)
		}
		return nil
	}
}

// IsLoggable reports whether the message type carries state that must converge
// across replicas. Chat messages, edits, deletions, reactions and delivery
// status controls are logged; handshake, subscription, manifest and device-list
// control stay outside.
func IsLoggable(t protocol.GhostMessage_Type) bool {
	switch t {
	case protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_FORWARD,
		protocol.GhostMessage_FILE,
		protocol.GhostMessage_EDIT,
		protocol.GhostMessage_DELETE,
		protocol.GhostMessage_REACTION,
		protocol.GhostMessage_REACTION_DELETE,
		protocol.GhostMessage_ACK,
		protocol.GhostMessage_EDIT_ACK:
		return true
	default:
		return false
	}
}
