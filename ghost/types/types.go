package types

import (
	"github.com/libp2p/go-libp2p/core/peer"
)

type GhostID string // internal short ID, length: 11

type PeerID string // lib2p2 peer.ID string representation, length: 52

func (p PeerID) Decode() (peer.ID, error) { return peer.Decode(string(p)) }
