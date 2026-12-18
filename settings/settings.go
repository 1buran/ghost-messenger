// Package settings owns user preferences that outlive one session.
package settings

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/logging"
)

var logger = logging.New("settings")

var defaultNetwork = domain.Network{
	NATPortMap: true,
	PortStart:  domain.DefaultPortStart,
	PortCount:  domain.DefaultPortCount,
}

// Store persists user preferences.
type Store interface {
	LoadQuickReactionCodes() ([]string, bool, error)
	SaveQuickReactionCodes([]string) error
	LoadNetwork() (domain.Network, bool, error)
	SaveNetwork(domain.Network) error
}

// Service keeps the current preferences in memory and persists changes.
type Service struct {
	mu      sync.RWMutex
	store   Store
	quick   []domain.Reaction
	network domain.Network
}

// NewService loads the preferences, saving the quick reaction defaults on first
// start.
func NewService(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("settings store is nil")
	}

	codes, ok, err := store.LoadQuickReactionCodes()
	if err != nil {
		return nil, fmt.Errorf("failed to load quick reactions: %w", err)
	}
	if !ok {
		codes = domain.DefaultQuickReactionCodes()
		if err := store.SaveQuickReactionCodes(codes); err != nil {
			return nil, fmt.Errorf("failed to save default quick reactions: %w", err)
		}
	}

	quick, err := domain.QuickReactionsByCode(codes)
	if err != nil {
		logger.Warn("stored quick reactions are invalid, using defaults", "error", err)
		quick = slices.Clone(domain.QuickReactions)
		if err := store.SaveQuickReactionCodes(domain.DefaultQuickReactionCodes()); err != nil {
			return nil, fmt.Errorf("failed to save default quick reactions: %w", err)
		}
	}

	network, ok, err := store.LoadNetwork()
	if err != nil {
		return nil, fmt.Errorf("failed to load network settings: %w", err)
	}
	if !ok {
		network = defaultNetwork
	}
	if err := domain.ValidateNetwork(network); err != nil {
		logger.Warn("stored network settings are invalid, using default port range", "error", err)
		network.PortStart = domain.DefaultPortStart
		network.PortCount = domain.DefaultPortCount
	}

	return &Service{store: store, quick: quick, network: network}, nil
}

// QuickReactions returns a copy of the current quick reaction row.
func (s *Service) QuickReactions() []domain.Reaction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.quick)
}

// SetQuickReaction replaces the reaction in slot with code. If code already
// occupies another slot, the two slots are swapped so the row stays unique.
func (s *Service) SetQuickReaction(slot int, code string) error {
	if slot < 0 || slot >= domain.QuickReactionSlots {
		return fmt.Errorf("failed to set quick reaction: slot %d is out of range", slot)
	}
	reaction, ok := domain.ReactionByCode(code)
	if !ok {
		return fmt.Errorf("failed to set quick reaction %q: not in the palette", code)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.quick[slot].Code == code {
		return nil
	}

	next := slices.Clone(s.quick)
	previous := next[slot]
	next[slot] = reaction
	for i := range next {
		if i != slot && next[i].Code == code {
			next[i] = previous
			break
		}
	}

	codes := make([]string, len(next))
	for i := range next {
		codes[i] = next[i].Code
	}
	if err := s.store.SaveQuickReactionCodes(codes); err != nil {
		return fmt.Errorf("failed to save quick reactions: %w", err)
	}
	s.quick = next
	return nil
}

// Network returns the current network preferences.
func (s *Service) Network() domain.Network {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.network
}

// SetNetwork validates and persists the network preferences.
func (s *Service) SetNetwork(network domain.Network) error {
	if err := domain.ValidateNetwork(network); err != nil {
		return fmt.Errorf("failed to set network settings: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.network.Equal(network) {
		return nil
	}
	if err := s.store.SaveNetwork(network); err != nil {
		return fmt.Errorf("failed to save network settings: %w", err)
	}
	s.network = network
	return nil
}
