package protocol

import (
	"strings"

	"github.com/1buran/ghost-messenger/types"
)

func (m *GhostMessage) SenderID() types.GhostID { return types.GhostID(m.GetSenderId()) }

// IsBotProtocol reports whether id is any version of the bot protocol.
func IsBotProtocol(id string) bool {
	return strings.HasPrefix(id, "/ghost/bot/")
}

// AllowedFromUnknown reports whether a message type may arrive from a peer that
// is not a saved contact. Conversation data requires consent established by the
// MEET handshake; the handshake itself, a bot manifest and an acknowledgment
// are protocol control and do not. A bot frame is allowed because START is what
// records the sender; the bot checks the frame type before acting.
func AllowedFromUnknown(t GhostMessage_Type) bool {
	switch t {
	case GhostMessage_MEET_REQUEST,
		GhostMessage_MEET_ACCEPT,
		GhostMessage_MEET_DECLINE,
		GhostMessage_MEET_UPDATE,
		GhostMessage_MEET_ACK,
		GhostMessage_MEET,
		GhostMessage_BOT,
		GhostMessage_ACK:
		return true
	default:
		return false
	}
}
