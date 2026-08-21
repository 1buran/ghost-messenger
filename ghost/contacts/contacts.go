package contacts

import (
	"errors"
	"fmt"
	"iter"
	"strings"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/ghost/types"
)

const internal = "ghost-" // note: used as placeholder, user cannot set similar

type Repository interface {
	// peers contract:
	Alias(id types.GhostID) string
	AliasPeer(id types.PeerID) string
	DeletePeer(id types.GhostID) error
	MarkPeerAsBot(id types.GhostID) error
	SaveAlias(id types.GhostID, alias string) error
	LoadPeers(fn func(id types.GhostID, alias string, bot bool) bool) error
	BotFlag(id types.GhostID) bool
	SavePeer(id types.PeerID, bot bool) error
	PeerSaved(id types.GhostID) bool
	PeerNode(id types.GhostID) (types.PeerID, error)
	GhostID(id types.PeerID) types.GhostID

	// rooms contract:
	SaveRoom(room string) error
	DeleteRoom(room string) error

	// specs contract:
	DeleteSpec(id types.GhostID) error
	LoadSpec(id types.GhostID) ([]byte, error)
	UpdateSpec(id types.GhostID, bs64 []byte) error
}

type Contact struct {
	ID    types.GhostID
	Alias string
	Bot   bool
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) PeerID(id types.GhostID) types.PeerID {
	node, _ := s.repo.PeerNode(id)
	return node
}

func (s *Service) Saved(id types.GhostID) bool         { return s.repo.PeerSaved(id) }
func (s *Service) Add(id types.PeerID, bot bool) error { return s.repo.SavePeer(id, bot) }
func (s *Service) Bot(id types.GhostID) bool           { return s.repo.BotFlag(id) }
func (s *Service) Alias(id types.GhostID) string       { return s.repo.Alias(id) }
func (s *Service) AliasPeer(id types.PeerID) string    { return s.repo.AliasPeer(id) }
func (s *Service) ID(node types.PeerID) types.GhostID  { return s.repo.GhostID(node) }

func (s *Service) PeerAddressMatch(peerID peer.ID, rawGhostID string) bool {
	if types.GhostID(rawGhostID) == s.repo.GhostID(types.PeerID(peerID.String())) {
		return true
	}
	return false
}

func (s *Service) Delete(id types.GhostID) {
	if err := s.repo.DeletePeer(id); err != nil {
		fmt.Printf("GHOST: delete peer from storage failed: %s", err)
	}
}

func (s *Service) SetAlias(id types.GhostID, alias string) {
	if err := s.repo.SaveAlias(id, alias); err != nil {
		fmt.Printf("GHOST: save alias to storage error: %s", err)
	}
}

func (s *Service) SetBot(id types.GhostID) {
	if err := s.repo.MarkPeerAsBot(id); err != nil {
		fmt.Printf("GHOST: save bot flag error: %s", err)
	}
}

func (s *Service) All() iter.Seq[Contact] {
	return func(yield func(Contact) bool) {
		s.repo.LoadPeers(func(id types.GhostID, alias string, bot bool) bool {
			contact := Contact{ID: id, Alias: alias, Bot: bot}
			return yield(contact)
		})
	}
}

func (s *Service) JoinRoom(room string) {
	if err := s.repo.SaveRoom(room); err != nil {
		fmt.Printf("GHOST: save room error: %s", err)
	}
}

func (s *Service) ExitRoom(room string) {
	if err := s.repo.DeleteRoom(room); err != nil {
		fmt.Printf("GHOST: delete room error: %s", err)
	}
}

func (s *Service) UpdateBotSpec(bot types.GhostID, bs64 []byte) {
	if err := s.repo.UpdateSpec(bot, bs64); err != nil {
		fmt.Printf("GHOST: update spec error: %s", err)
	}
}

func (s *Service) DeleteBotSpec(bot types.GhostID) {
	if err := s.repo.DeleteSpec(bot); err != nil {
		fmt.Printf("GHOST: delete spec error: %s", err)
	}
}

func (s *Service) LoadBotSpec(bot types.GhostID) (data []byte) {
	var err error
	if data, err = s.repo.LoadSpec(bot); err != nil {
		return nil
	}
	return
}

func ValidateAlias(name string) error {
	if len(name) < 5 {
		return errors.New("alias must contains at least 5 characters")
	}

	if strings.HasPrefix(name, internal) {
		return fmt.Errorf("alias started from %q is not allowed", internal)
	}
	return nil
}
