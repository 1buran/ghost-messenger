package contacts

import (
	"fmt"
	"iter"
	"strings"
	"sync"
)

const internal = "ghost-" // note: used as placeholder, user cannot set similar

type Repository interface {
	SaveData(key string, val []byte) error
	LoadPeerAliases() (map[string]string, error)
	GenerateAliasKey(id string) string
}

type Service struct {
	repo    Repository
	aliases map[string]string // peer ID -> Alias
	shorts  map[string]string // peer short ID -> full ID

	me string // my alias

	mu sync.RWMutex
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

func (s *Service) SetAlias(id string, alias string) {
	s.mu.Lock()
	s.aliases[id] = alias
	s.mu.Unlock()

	key := s.repo.GenerateAliasKey(id)
	if err := s.repo.SaveData(key, []byte(alias)); err != nil {
		fmt.Printf("GHOST: save alias to storage error: %s", err)
	}
}

func (s *Service) Alias(id string) (name string, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	name, ok = s.aliases[id]
	return
}

func (s *Service) All() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		s.mu.RLock()
		defer s.mu.RUnlock()

		for id, alias := range s.aliases {
			if !yield(id, alias) {
				return
			}
		}
	}
}

func (s *Service) Load() (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.aliases, err = s.repo.LoadPeerAliases()
	if err != nil {
		return err
	}

	for id := range s.aliases {
		s.shorts[PeerIDSuffix(id)] = id
	}
	return
}

func (s *Service) SetMeet(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.me = name
}

func (s *Service) Meet() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.me
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo, aliases: make(map[string]string), shorts: make(map[string]string),
	}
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

func DefaultAlias(suffix string) string { return internal + suffix }

func PeerIDSuffix(id string) string {
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	return id
}
