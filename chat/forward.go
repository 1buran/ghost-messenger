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

// Forward sends the stored messages ids as copies to every target. Each target
// gets its own outer message ID, while the inner payload is reused. A source
// forward is flattened, so a forward never nests another FORWARD.
func (s Service) Forward(ids []string, to []types.GhostID) {
	if s.store == nil || len(ids) == 0 || len(to) == 0 {
		return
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

	// The whole batch runs inside one dispatcher effect, and therefore in one
	// goroutine: the sends below are sequential, so a slow target delays the
	// rest. A per-message failure is recorded and the loop continues, so one bad
	// target does not abort the batch. This is acceptable for the current caps
	// (20 messages × 20 targets). To speed it up, either dispatch one
	// OutgoingForward per target (one effect per target), or keep this effect
	// and fan the targets out through a small bounded worker pool (e.g. four
	// goroutines); the worker pool is the smaller change and keeps the source
	// payloads loaded once.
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
			s.save(outer, data, target)
			s.notify.NotifySendForward(outer.GetId(), item.note, item.inner, target, s.repo.Alias(target))
			_ = s.sendWithStatus(outer, data, target)
		}
	}
}
