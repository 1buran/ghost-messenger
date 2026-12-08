package messages

import (
	"errors"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// acker sends message acknowledgments.
type acker interface {
	SendAck(msgID string, to types.PeerID, peer types.GhostID) error
	SendEditAck(msgID string, to types.PeerID, peer types.GhostID) error
}

// AckModel acknowledges incoming message types that require an ACK. It is a
// separate dispatcher consumer from Router, so ACK and storage are independent
// effects.
type AckModel struct {
	ack acker
}

// NewAckModel returns an AckModel backed by ack.
func NewAckModel(ack acker) (*AckModel, error) {
	if ack == nil {
		return nil, errors.New("acker is nil")
	}
	return &AckModel{ack: ack}, nil
}

// Update implements core.Model.
func (m *AckModel) Update(msg core.Msg) core.Effect {
	in, ok := msg.(*protocol.Incoming)
	if !ok || in == nil || in.Message == nil {
		return nil
	}
	gm := in.Message
	if !needsAck(gm) {
		return nil
	}
	to := types.PeerID(in.Peer.String())
	peer := gm.SenderID()
	if to == "" || peer == "" {
		return nil
	}
	return func() core.Msg {
		if gm.GetType() == protocol.GhostMessage_EDIT {
			_ = m.ack.SendEditAck(gm.GetId(), to, peer)
			return nil
		}
		_ = m.ack.SendAck(gm.GetId(), to, peer)
		return nil
	}
}

// needsAck reports whether a message requires an acknowledgment.
func needsAck(msg *protocol.GhostMessage) bool {
	switch msg.GetType() {
	case protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_FORWARD:
		return true
	case protocol.GhostMessage_SUBSCRIBE,
		protocol.GhostMessage_UNSUBSCRIBE:
		return domain.IsRoomName(msg.GetText())
	case protocol.GhostMessage_REACTION:
		return domain.IsUUID(msg.GetText()) && domain.IsReactionCode(string(msg.GetBlob()))
	case protocol.GhostMessage_REACTION_DELETE,
		protocol.GhostMessage_DELETE,
		protocol.GhostMessage_EDIT:
		return domain.IsUUID(msg.GetText())
	default:
		return false
	}
}
