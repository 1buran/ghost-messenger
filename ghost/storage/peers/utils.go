package peers

import (
	"encoding/base64"

	"github.com/1buran/ghost-messenger/ghost/types"
	"lukechampine.com/blake3"
)

func EncryptPeerID(id types.PeerID) types.GhostID {
	hash := blake3.Sum256([]byte(id))
	return types.GhostID(base64.RawURLEncoding.EncodeToString(hash[:8]))
}
