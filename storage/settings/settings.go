// Package settings stores user preferences in BadgerDB under the settings:
// prefix.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/storage/dbutil"
)

const (
	quickReactionsKey = "settings:quick-reactions"
	networkKey        = "settings:network"
)

type networkRecord struct {
	IPv6Enabled bool                `json:"ipv6"`
	NATPortMap  bool                `json:"nat_port_map"`
	PortStart   int                 `json:"port_start"`
	PortCount   int                 `json:"port_count"`
	Relay       map[string][]string `json:"relay"`
}

// Repo stores user preferences in BadgerDB.
type Repo struct {
	db *badger.DB
}

// New returns a Repo backed by db.
func New(db *badger.DB) *Repo {
	return &Repo{db: db}
}

// LoadQuickReactionCodes returns the stored quick reaction codes. The boolean
// is false when the preference has never been saved.
func (r Repo) LoadQuickReactionCodes() ([]string, bool, error) {
	value, err := dbutil.Load(r.db, quickReactionsKey)
	if errors.Is(err, badger.ErrKeyNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("failed to load quick reactions: %w", err)
	}

	var codes []string
	if err := json.Unmarshal(value, &codes); err != nil {
		return nil, false, fmt.Errorf("failed to decode quick reactions: %w", err)
	}
	return codes, true, nil
}

// SaveQuickReactionCodes stores the quick reaction codes.
func (r Repo) SaveQuickReactionCodes(codes []string) error {
	value, err := json.Marshal(codes)
	if err != nil {
		return fmt.Errorf("failed to encode quick reactions: %w", err)
	}
	if err := dbutil.Save(r.db, quickReactionsKey, value); err != nil {
		return fmt.Errorf("failed to save quick reactions: %w", err)
	}
	return nil
}

// LoadNetwork returns the stored network preferences. The boolean is false when
// the preference has never been saved.
func (r Repo) LoadNetwork() (domain.Network, bool, error) {
	value, err := dbutil.Load(r.db, networkKey)
	if errors.Is(err, badger.ErrKeyNotFound) {
		return domain.Network{}, false, nil
	}
	if err != nil {
		return domain.Network{}, false, fmt.Errorf("failed to load network settings: %w", err)
	}

	var record networkRecord
	if err := json.Unmarshal(value, &record); err != nil {
		return domain.Network{}, false, fmt.Errorf("failed to decode network settings: %w", err)
	}
	return domain.Network{
		IPv6Enabled: record.IPv6Enabled,
		NATPortMap:  record.NATPortMap,
		PortStart:   record.PortStart,
		PortCount:   record.PortCount,
		Relays:      record.Relay,
	}, true, nil
}

// SaveNetwork stores the network preferences as one JSON object.
func (r Repo) SaveNetwork(network domain.Network) error {
	relays := network.Relays
	if relays == nil {
		relays = map[string][]string{}
	}
	value, err := json.Marshal(networkRecord{
		IPv6Enabled: network.IPv6Enabled,
		NATPortMap:  network.NATPortMap,
		PortStart:   network.PortStart,
		PortCount:   network.PortCount,
		Relay:       relays,
	})
	if err != nil {
		return fmt.Errorf("failed to encode network settings: %w", err)
	}
	if err := dbutil.Save(r.db, networkKey, value); err != nil {
		return fmt.Errorf("failed to save network settings: %w", err)
	}
	return nil
}
