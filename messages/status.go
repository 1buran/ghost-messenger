package messages

import (
	"errors"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
)

// statusStore updates the delivery status of an outgoing message.
type statusStore interface {
	UpdateMessageStatus(id []byte, update func(current Status) Status) error
}

// StatusModel applies incoming ACKs to the delivery status of outgoing
// messages. It is independent from AckModel, which sends ACKs for incoming
// messages.
type StatusModel struct {
	store statusStore
}

// NewStatusModel returns a StatusModel backed by store.
func NewStatusModel(store statusStore) (*StatusModel, error) {
	if store == nil {
		return nil, errors.New("status store is nil")
	}
	return &StatusModel{store: store}, nil
}

// Update implements core.Model.
func (m *StatusModel) Update(msg core.Msg) core.Effect {
	in, ok := msg.(*protocol.Incoming)
	if !ok || in == nil || in.Message == nil || in.Message.GetType() != protocol.GhostMessage_ACK {
		return nil
	}
	id := in.Message.GetText()
	if !domain.IsUUID(id) {
		return nil
	}
	return func() core.Msg {
		err := m.store.UpdateMessageStatus([]byte(id), func(current Status) Status {
			if current == Received {
				return current
			}
			return Delivered
		})
		if err != nil && !errors.Is(err, ErrNotFound) {
			logger.Warn("failed to mark message delivered", "id", id, "error", err)
		}
		return nil
	}
}
