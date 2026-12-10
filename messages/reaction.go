package messages

import (
	"errors"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// reactionStore stores reaction state keyed by message ID and sender.
type reactionStore interface {
	SaveReactionEvent(msgID string, from types.GhostID, code string, eventID string) error
	DeleteReactionEvent(msgID string, from types.GhostID, eventID string) error
}

// ReactionModel persists incoming reactions as state attached to their
// messages. It is separate from SaveModel: a reaction is not a history message
// of its own, so it must not consume a place in the feed.
type ReactionModel struct {
	store reactionStore
}

// NewReactionModel returns a ReactionModel backed by store.
func NewReactionModel(store reactionStore) (*ReactionModel, error) {
	if store == nil {
		return nil, errors.New("reaction store is nil")
	}
	return &ReactionModel{store: store}, nil
}

// Update implements core.Model.
func (m *ReactionModel) Update(msg core.Msg) core.Effect {
	in, ok := msg.(*protocol.Incoming)
	if !ok || in == nil || in.Message == nil {
		return nil
	}

	reaction := in.Message
	msgID, from := reaction.GetText(), reaction.SenderID()
	if !domain.IsUUID(msgID) || from == "" {
		return nil
	}

	switch reaction.GetType() {
	case protocol.GhostMessage_REACTION:
		code := string(reaction.GetBlob())
		if !domain.IsReactionCode(code) {
			return nil
		}
		return func() core.Msg {
			if err := m.store.SaveReactionEvent(msgID, from, code, reaction.GetId()); err != nil {
				logger.Warn("failed to save reaction", "msgID", msgID, "from", from, "error", err)
			}
			return nil
		}
	case protocol.GhostMessage_REACTION_DELETE:
		return func() core.Msg {
			if err := m.store.DeleteReactionEvent(msgID, from, reaction.GetId()); err != nil {
				logger.Warn("failed to delete reaction", "msgID", msgID, "from", from, "error", err)
			}
			return nil
		}
	default:
		return nil
	}
}
