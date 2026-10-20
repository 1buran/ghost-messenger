package messages

import (
	"errors"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/types"
)

// OutgoingText asks the outbox to send a text message.
type OutgoingText struct {
	To   types.GhostID
	Text string
}

// OutgoingImage asks the outbox to send an image message.
type OutgoingImage struct {
	To    types.GhostID
	Data  []byte
	Title string
}

// sender delivers outgoing messages to the network.
type sender interface {
	SendText(text string, to types.GhostID) (string, error)
	SendImage(data []byte, title string, to types.GhostID)
}

// todo: a failed send currently becomes a chat.Service.NotifyAlert while the
// history already records Failed. Publish status changes over SSE so the UI
// can mark the message with "!" and offer a retry action instead of showing a
// blocking alert. A retry needs a send path for an already stored outgoing
// message so it reuses the same message ID.

// Outbox handles outgoing messages: the actual network send happens inside
// the returned effects, so producers never block on delivery. It implements
// core.Model.
type Outbox struct {
	send sender
}

// NewOutbox returns an Outbox with the given sender. The sender must be
// non-nil.
func NewOutbox(send sender) (*Outbox, error) {
	if send == nil {
		return nil, errors.New("send is nil")
	}
	return &Outbox{send: send}, nil
}

// Update implements core.Model.
func (o *Outbox) Update(msg core.Msg) core.Effect {
	switch msg := msg.(type) {
	case OutgoingText:
		return func() core.Msg {
			_, _ = o.send.SendText(msg.Text, msg.To)
			return nil
		}
	case OutgoingImage:
		return func() core.Msg {
			o.send.SendImage(msg.Data, msg.Title, msg.To)
			return nil
		}
	}
	return nil
}
