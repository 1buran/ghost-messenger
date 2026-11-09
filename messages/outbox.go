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

// OutgoingReaction asks the outbox to attach a reaction code to the message.
// Toggle removes the reaction instead when it already has that code.
type OutgoingReaction struct {
	To     types.GhostID
	MsgID  string
	Code   string
	Toggle bool
}

// OutgoingForward asks the outbox to forward the stored messages to every
// target. The messages are read and copied inside the effect, not in the HTTP
// handler.
type OutgoingForward struct {
	IDs []string
	To  []types.GhostID
}

// sender delivers outgoing messages to the network.
type sender interface {
	SendText(text string, to types.GhostID) (string, error)
	SendImage(data []byte, title string, to types.GhostID)
	SetReaction(msgID, code string, to types.GhostID) (string, error)
	ToggleReaction(msgID, code string, to types.GhostID) (string, error)
	Forward(ids []string, to []types.GhostID)
}

// todo: a failed send marks the message over SSE and still raises a blocking
// alert; a retry action needs a send path for an already stored outgoing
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
	case OutgoingReaction:
		return func() core.Msg {
			if msg.Toggle {
				_, _ = o.send.ToggleReaction(msg.MsgID, msg.Code, msg.To)
			} else {
				_, _ = o.send.SetReaction(msg.MsgID, msg.Code, msg.To)
			}
			return nil
		}
	case OutgoingForward:
		// One effect for the whole batch; chat.Service.Forward owns the
		// sequential send loop and documents the options for parallelising it.
		return func() core.Msg {
			o.send.Forward(msg.IDs, msg.To)
			return nil
		}
	}
	return nil
}
