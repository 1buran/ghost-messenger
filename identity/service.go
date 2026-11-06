// Package identity owns the local Ghost identity.
//
// This file is the local identity: the alias, the local Ghost ID and the alias
// broadcast. The MEET handshake lives in the handshake package.
package identity

import (
	"github.com/1buran/ghost-messenger/types"
)

// Roster is the contact state the local identity needs.
type Roster interface {
	Alias(id types.GhostID) string
	ID(id types.PeerID) types.GhostID
	Saved(id types.GhostID) bool
	SetAlias(id types.GhostID, alias string)
}

// Network reports the peers that are connected right now.
type Network interface {
	ConnectedPeers() (peers, bots []types.PeerID) // get connected peers (expected peer ids)
}

// AliasChat announces the local name to saved contacts.
type AliasChat interface {
	SendMeetUpdate(alias string, to types.GhostID)
}

// Service owns the local identity: the alias, the local Ghost ID and the alias
// broadcast. The MEET handshake lives in the handshake package.
type Service struct {
	roster   Roster
	network  Network
	chat     AliasChat
	myPeerID types.GhostID
}

// NewService returns a local identity service.
func NewService(roster Roster, network Network, chat AliasChat, myPeerID types.GhostID) *Service {
	return &Service{
		roster:   roster,
		network:  network,
		chat:     chat,
		myPeerID: myPeerID,
	}
}

// Alias returns the local name.
func (s *Service) Alias() string { return s.roster.Alias(s.myPeerID) }

// PeerID returns the local Ghost ID.
func (s *Service) PeerID() types.GhostID { return s.myPeerID }

// SetAlias stores a new local name and updates the local roster record.
func (s *Service) SetAlias(alias string) {
	s.roster.SetAlias(s.myPeerID, alias)
}

// BroadcastAlias tells every saved contact that is connected right now the new
// local name.
func (s *Service) BroadcastAlias() {
	alias := s.Alias()
	peers, _ := s.network.ConnectedPeers()
	for _, p := range peers {
		id := s.roster.ID(p)
		if !s.roster.Saved(id) {
			continue
		}
		s.chat.SendMeetUpdate(alias, id)
	}
}
