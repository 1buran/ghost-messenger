package contacts

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
	"sync"
)

const internal = "ghost-" // note: used as placeholder, user cannot set similar

type Repository interface {
	DeleteData(key string) error
	SaveData(key string, val []byte) error
	LoadPeers(fn func(id, alias string, bot bool)) error
	GenerateBotKey(id string) string
	GenerateAliasKey(id string) string
	SaveRoom(room string) error
	DeleteRoom(room string) error
	UpdateSpec(id string, bs64 []byte) error
	LoadSpec(id string) ([]byte, error)
	DeleteSpec(id string) error
}

type Contact struct {
	ID, Alias string
	Bot       bool
}

type Service struct {
	repo   Repository
	peers  map[string]Contact // peer id -> Contact
	shorts map[string]string  // short id -> peer id
	mu     sync.RWMutex
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, peers: make(map[string]Contact),
		shorts: make(map[string]string)}
}

func (s *Service) SetShort(id, short string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.shorts[short] = id
}

func (s *Service) PeerID(short string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.shorts[short]
}

func (s *Service) Delete(id string) {
	s.mu.Lock()
	delete(s.peers, id)
	delete(s.shorts, PeerIDSuffix(id))
	s.mu.Unlock()

	key := s.repo.GenerateAliasKey(id)
	if err := s.repo.DeleteData(key); err != nil {
		fmt.Printf("GHOST: delete peer from storage failed: %s", err)
	}
}

func (s *Service) SetAlias(id string, alias string) {
	s.mu.Lock()
	if peer, ok := s.peers[id]; ok {
		peer.Alias = alias
		s.peers[id] = peer
	} else {
		s.peers[id] = Contact{ID: id, Alias: alias}
	}
	s.mu.Unlock()

	key := s.repo.GenerateAliasKey(id)
	if err := s.repo.SaveData(key, []byte(alias)); err != nil {
		fmt.Printf("GHOST: save alias to storage error: %s", err)
	}
}

func (s *Service) Alias(id string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	c, ok := s.peers[id]
	if !ok {
		return "", ok
	}
	return c.Alias, ok
}

func (s *Service) SetBot(id string) {
	s.mu.Lock()
	if peer, ok := s.peers[id]; ok {
		peer.Bot = true
		s.peers[id] = peer
	} else {
		s.peers[id] = Contact{ID: id, Bot: true}
	}
	s.mu.Unlock()

	key := s.repo.GenerateBotKey(id)
	if err := s.repo.SaveData(key, []byte("1")); err != nil {
		fmt.Printf("GHOST: save bot flag error: %s", err)
	}
}

func (s *Service) Bot(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	peer, ok := s.peers[id]
	if !ok {
		return false
	}

	return peer.Bot
}

func (s *Service) All() iter.Seq[Contact] {
	return func(yield func(Contact) bool) {
		s.mu.RLock()
		defer s.mu.RUnlock()

		ids := slices.Sorted(maps.Keys(s.peers))
		for _, id := range ids {
			if !yield(s.peers[id]) {
				return
			}
		}
	}
}

func (s *Service) Load() (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.repo.LoadPeers(func(id string, alias string, bot bool) {
		s.peers[id] = Contact{ID: id, Alias: alias, Bot: bot}
		s.shorts[PeerIDSuffix(id)] = id
	})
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

func (s *Service) UpdateBotSpec(bot string, bs64 []byte) {
	if err := s.repo.UpdateSpec(bot, bs64); err != nil {
		fmt.Printf("GHOST: update spec error: %s", err)
	}
}

func (s *Service) DeleteBotSpec(bot string) {
	if err := s.repo.DeleteSpec(bot); err != nil {
		fmt.Printf("GHOST: delete spec error: %s", err)
	}
}

func (s *Service) LoadBotSpec(bot string) (data []byte) {
	var err error
	if data, err = s.repo.LoadSpec(bot); err != nil {
		return nil
	}
	return
}

func DefaultAlias(suffix string) string { return internal + suffix }

func PeerIDSuffix(id string) string {
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	return id
}

func ValidateAlias(name string) error {
	if len(name) < 5 {
		return fmt.Errorf("alias must contains at least 5 characters")
	}

	if strings.HasPrefix(name, internal) {
		return fmt.Errorf("alias started from %q is not allowed", internal)
	}
	return nil
}
