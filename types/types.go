package types

import (
	"encoding/base64"

	"lukechampine.com/blake3"

	"github.com/libp2p/go-libp2p/core/peer"
)

// GhostID is the external short ID of a contact (length: 11). In v2 it is the
// account ID; the legacy derivation from a device PeerID is kept for
// compatibility.
type GhostID string

// PeerID is the libp2p peer ID string representation (length: 52).
type PeerID string

func (p PeerID) Decode() (peer.ID, error) { return peer.Decode(string(p)) }

// ShortID returns the 11-character external ID derived from a peer ID. It is
// the same format that GhostID used in v1, so an account key that was already a
// device key keeps its old GhostID.
func ShortID(id PeerID) GhostID {
	sum := blake3.Sum256([]byte(id))
	return GhostID(base64.RawURLEncoding.EncodeToString(sum[:8]))
}
