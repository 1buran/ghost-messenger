package peers

import (
	"github.com/1buran/ghost-messenger/types"
)

// EncryptPeerID returns the legacy short contact ID derived from a peer ID.
func EncryptPeerID(id types.PeerID) types.GhostID {
	return types.ShortID(id)
}
