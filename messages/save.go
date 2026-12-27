package messages

import (
	"errors"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// messageStore stores incoming messages.
type messageStore interface {
	SaveMessage(peer types.GhostID, id, data []byte, status Status, direction Direction) ([]byte, error)
}

// SaveModel persists incoming message types that belong in the history.
type SaveModel struct {
	store messageStore
}

// NewSaveModel returns a SaveModel backed by store.
func NewSaveModel(store messageStore) (*SaveModel, error) {
	if store == nil {
		return nil, errors.New("message store is nil")
	}
	return &SaveModel{store: store}, nil
}

// Update implements core.Model.
func (m *SaveModel) Update(msg core.Msg) core.Effect {
	in, ok := msg.(*protocol.Incoming)
	if !ok || in == nil || in.Message == nil {
		return nil
	}
	gm, payload := in.Message, in.Payload
	if !needsSave(gm.GetType()) {
		return nil
	}
	from := gm.SenderID()
	return func() core.Msg {
		m.save(gm, from, payload)
		return nil
	}
}

// needsSave reports whether a message type is persisted. Reactions are state
// attached to a message and are persisted by ReactionModel, not as history
// messages.
func needsSave(t protocol.GhostMessage_Type) bool {
	switch t {
	case protocol.GhostMessage_TEXT, protocol.GhostMessage_HTML, protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_FORWARD:
		return true
	default:
		return false
	}
}

// save stores msg in the history. It uses the payload carried by Incoming, so
// it does not marshal the message again; an empty payload is marshaled as a
// fallback for local tests. A duplicate is ignored here: AckModel still
// acknowledges it, while Router renders the incoming message independently.
func (m *SaveModel) save(msg *protocol.GhostMessage, from types.GhostID, payload []byte) {
	if len(payload) == 0 {
		var err error
		payload, err = proto.Marshal(msg)
		if err != nil {
			logger.Warn("failed to marshal incoming message", "peer", from, "error", err)
			return
		}
	}
	_, err := m.store.SaveMessage(from, []byte(msg.GetId()), payload, Received, Incoming)
	if err != nil && !errors.Is(err, ErrDuplicate) && !errors.Is(err, ErrDeleted) {
		logger.Warn("failed to save incoming message", "peer", from, "error", err)
	}
}
