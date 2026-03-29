package identity

type Roster interface {
	SetAlias(id, alias string)
}

type Network interface {
	ConnectedPeers() (peers []string, bots []string) // get connected peers (expected peer ids)
}

type Chat interface {
	SendMeet(to, alias string) // tell peer about new alias
}

type Service struct {
	roster  Roster
	network Network
	chat    Chat

	myPeerID, myAlias string
}

func (s Service) Alias() string  { return s.myAlias }
func (s Service) PeerID() string { return s.myPeerID }

func (s *Service) SetAlias(alias string) {
	s.myAlias = alias
	s.roster.SetAlias(s.myPeerID, alias)
}

func (s *Service) BroadcastAlias() {
	peers, _ := s.network.ConnectedPeers()
	for _, p := range peers {
		s.chat.SendMeet(p, s.myAlias)
	}
}

func NewService(roster Roster, network Network, chat Chat, myPeerID, myAlias string) *Service {
	return &Service{
		network:  network,
		roster:   roster,
		chat:     chat,
		myPeerID: myPeerID,
		myAlias:  myAlias,
	}
}
