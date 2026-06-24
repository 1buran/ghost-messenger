package identity

import "github.com/1buran/ghost-messenger/ghost/types"

type Roster interface {
	SetAlias(id types.GhostID, alias string)
	ID(id types.PeerID) types.GhostID
}

type Network interface {
	ConnectedPeers() (peers, bots []types.PeerID) // get connected peers (expected peer ids)
}

type Chat interface {
	SendMeet(alias string, to types.GhostID) // tell peer about new alias
}

type Service struct {
	roster  Roster
	network Network
	chat    Chat

	myPeerID types.GhostID
	myAlias  string
}

func (s Service) Alias() string         { return s.myAlias }
func (s Service) PeerID() types.GhostID { return s.myPeerID }

func (s *Service) SetAlias(alias string) {
	s.myAlias = alias
	s.roster.SetAlias(s.myPeerID, alias)
}

func (s *Service) BroadcastAlias() {
	peers, _ := s.network.ConnectedPeers()
	for _, p := range peers {
		s.chat.SendMeet(s.myAlias, s.roster.ID(p))
	}
}

func NewService(roster Roster, network Network, chat Chat, myPeerID types.GhostID, myAlias string) *Service {
	return &Service{
		network:  network,
		roster:   roster,
		chat:     chat,
		myPeerID: myPeerID,
		myAlias:  myAlias,
	}
}
