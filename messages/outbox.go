package messages

import (
	"errors"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/protocol"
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

// OutgoingFile asks the outbox to send a FILE message. The ID is chosen by the
// producer so a retry can reuse the same transfer.
type OutgoingFile struct {
	To         types.GhostID
	ID         string
	Descriptor *protocol.GhostFileTransfer
	Caption    string
}

// OutgoingReaction asks the outbox to attach a reaction code to the message.
// Toggle removes the reaction instead when it already has that code.
type OutgoingReaction struct {
	To     types.GhostID
	MsgID  string
	Code   string
	Toggle bool
}

// OutgoingDelete asks the outbox to wipe a stored message. Own outgoing
// messages also queue a DELETE for the peer when they may already be there.
type OutgoingDelete struct {
	To    types.GhostID
	MsgID string
}

// OutgoingEdit asks the outbox to replace the payload of a stored message.
// Own outgoing messages also queue an EDIT for the peer when they may already
// be there.
type OutgoingEdit struct {
	To      types.GhostID
	MsgID   string
	Payload *protocol.GhostMessage
}

// OutgoingBotFrame asks the outbox to send one typed bot protocol frame. The
// frame is control data: it is not stored in the history.
type OutgoingBotFrame struct {
	To    types.GhostID
	Frame *protocol.GhostBot
}

// OutgoingForward asks the outbox to forward the stored messages to every
// target. The messages are read and copied inside the effect, not in the HTTP
// handler.
type OutgoingForward struct {
	IDs []string
	To  []types.GhostID
}

// OutgoingQuickForward asks the outbox to forward one stored message back to
// the conversation it belongs to and, when Text is not empty, to send the text
// as a comment right after the forward. If the source is already gone, the
// comment is sent to To instead.
type OutgoingQuickForward struct {
	MsgID string
	To    types.GhostID
	Text  string
}

// sender stores outgoing messages and sends control messages. The network
// delivery of queued messages belongs to Worker.
type sender interface {
	SaveText(text string, to types.GhostID) (string, error)
	SaveImage(data []byte, title string, to types.GhostID) (string, error)
	SaveFile(id string, desc *protocol.GhostFileTransfer, caption string, to types.GhostID) (string, error)
	DeleteMessage(msgID string, to types.GhostID) (string, error)
	EditMessage(msgID string, payload *protocol.GhostMessage, to types.GhostID) (string, error)
	SetReaction(msgID, code string, to types.GhostID) (string, error)
	ToggleReaction(msgID, code string, to types.GhostID) (string, error)
	SaveForward(ids []string, to []types.GhostID) []SavedMessage
	SaveQuickForward(msgID, text string, to types.GhostID) []SavedMessage
	SendBotFrame(frame *protocol.GhostBot, to types.GhostID) error
}

// Outbox handles outgoing messages: the actual network send happens in the
// queue worker, so producers never block on delivery. It implements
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
			id, err := o.send.SaveText(msg.Text, msg.To)
			if err != nil {
				return nil
			}
			return MessageQueued{ID: id}
		}
	case OutgoingImage:
		return func() core.Msg {
			id, err := o.send.SaveImage(msg.Data, msg.Title, msg.To)
			if err != nil {
				return nil
			}
			return MessageQueued{ID: id}
		}
	case OutgoingFile:
		return func() core.Msg {
			id, err := o.send.SaveFile(msg.ID, msg.Descriptor, msg.Caption, msg.To)
			if err != nil {
				return nil
			}
			return MessageQueued{ID: id}
		}
	case OutgoingReaction:
		return func() core.Msg {
			var (
				id  string
				err error
			)
			if msg.Toggle {
				id, err = o.send.ToggleReaction(msg.MsgID, msg.Code, msg.To)
			} else {
				id, err = o.send.SetReaction(msg.MsgID, msg.Code, msg.To)
			}
			if err != nil || id == "" {
				return nil
			}
			return MessageQueued{ID: id}
		}
	case OutgoingDelete:
		return func() core.Msg {
			id, err := o.send.DeleteMessage(msg.MsgID, msg.To)
			if err != nil || id == "" {
				return nil
			}
			return MessageQueued{ID: id}
		}
	case OutgoingEdit:
		return func() core.Msg {
			id, err := o.send.EditMessage(msg.MsgID, msg.Payload, msg.To)
			if err != nil || id == "" {
				return nil
			}
			return MessageQueued{ID: id}
		}
	case OutgoingBotFrame:
		return func() core.Msg {
			if err := o.send.SendBotFrame(msg.Frame, msg.To); err != nil {
				logger.Warn("failed to send the bot frame", "peer", msg.To, "error", err)
			}
			return nil
		}
	case OutgoingForward:
		return func() core.Msg {
			saved := o.send.SaveForward(msg.IDs, msg.To)
			if len(saved) == 0 {
				return nil
			}
			return MessagesQueued{Messages: saved}
		}
	case OutgoingQuickForward:
		return func() core.Msg {
			saved := o.send.SaveQuickForward(msg.MsgID, msg.Text, msg.To)
			if len(saved) == 0 {
				return nil
			}
			return MessagesQueued{Messages: saved}
		}
	}
	return nil
}
