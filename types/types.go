package types

import (
	"github.com/libp2p/go-libp2p/core/peer"
)

// GhostID is the internal short ID of a contact (length: 11).
type GhostID string

// PeerID is the libp2p peer ID string representation (length: 52).
type PeerID string

func (p PeerID) Decode() (peer.ID, error) { return peer.Decode(string(p)) }
