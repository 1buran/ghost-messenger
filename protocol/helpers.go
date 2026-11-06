package protocol

import "github.com/1buran/ghost-messenger/types"

func (m *GhostMessage) SenderID() types.GhostID { return types.GhostID(m.GetSenderId()) }

// AllowedFromUnknown reports whether a message type may arrive from a peer that
// is not a saved contact. Conversation data requires consent established by the
// MEET handshake; the handshake itself, a bot specification and an
// acknowledgment are protocol control and do not.
func AllowedFromUnknown(t GhostMessage_Type) bool {
	switch t {
	case GhostMessage_MEET_REQUEST,
		GhostMessage_MEET_ACCEPT,
		GhostMessage_MEET_DECLINE,
		GhostMessage_MEET_UPDATE,
		GhostMessage_MEET_ACK,
		GhostMessage_MEET,
		GhostMessage_SPEC,
		GhostMessage_ACK:
		return true
	default:
		return false
	}
}
