package protocol

import "github.com/1buran/ghost-messenger/types"

func (m *GhostMessage) SenderID() types.GhostID { return types.GhostID(m.GetSenderId()) }
