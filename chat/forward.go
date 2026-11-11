package chat

import (
	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// forwardItem is one prepared forwarded message: the content-only inner
// message, its marshaled payload, and the attribution line.
type forwardItem struct {
	inner   *protocol.GhostMessage
	payload []byte
	note    string
}

// SaveForward stores copies of the messages ids for every target. Each target
// gets its own outer message ID, while the inner payload is reused. A source
// forward is flattened, so a forward never nests another FORWARD.
func (s Service) SaveForward(ids []string, to []types.GhostID) []messages.SavedMessage {
	if s.store == nil || len(ids) == 0 || len(to) == 0 {
		return nil
	}

	items := make([]forwardItem, 0, len(ids))
	for _, id := range ids {
		body, err := s.store.RawMessage([]byte(id))
		if err != nil {
			logger.Warn("failed to load message for forwarding", "id", id, "error", err)
			continue
		}

		src := new(protocol.GhostMessage)
		if err := proto.Unmarshal(body, src); err != nil {
			logger.Warn("failed to decode message for forwarding", "id", id, "error", err)
			continue
		}

		inner, note, err := messages.ForwardContent(src)
		if err != nil {
			logger.Warn("failed to prepare message for forwarding", "id", id, "error", err)
			continue
		}
		if note == "" {
			note = messages.ForwardNote(s.repo.Alias(src.SenderID()), src.GetTimestamp())
		}

		payload, err := messages.ForwardPayload(inner)
		if err != nil {
			logger.Warn("failed to marshal forwarded content", "id", id, "error", err)
			continue
		}
		items = append(items, forwardItem{inner: inner, payload: payload, note: note})
	}

	saved := make([]messages.SavedMessage, 0, len(to)*len(items))
	for _, target := range to {
		for _, item := range items {
			outer := protocol.NewBlobMessage(
				s.fromID,
				protocol.GhostMessage_FORWARD,
				item.payload,
				item.note,
			)
			data, err := s.marshal(outer, target)
			if err != nil {
				continue
			}
			if err := s.save(outer, data, target); err != nil {
				continue
			}
			s.notify.NotifySendForward(outer.GetId(), item.note, item.inner, target, s.repo.Alias(target))
			saved = append(saved, messages.SavedMessage{Peer: target, ID: outer.GetId()})
		}
	}
	return saved
}

// Forward stores the forwarded messages and attempts delivery immediately. The
// outbox uses SaveForward and lets the worker deliver them.
func (s Service) Forward(ids []string, to []types.GhostID) {
	for _, item := range s.SaveForward(ids, to) {
		_ = s.Deliver([]byte(item.ID))
	}
}
