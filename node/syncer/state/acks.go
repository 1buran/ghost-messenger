package state

import (
	"encoding/json"
	"fmt"

	"github.com/1buran/ghost-messenger/types"
)

const (
	// contactAcksPrefix stores the last acknowledged contact updated_at per peer.
	contactAcksPrefix = "sync:contacts:acked:"
)

// ackedTimes maps a contact ID to the newest updated_at (UnixNano) that a peer
// has acknowledged.
type ackedTimes map[types.GhostID]int64

// ContactAcks stores the newest contact timestamp each peer is known to have.
type ContactAcks struct {
	store RuntimeStore
}

// NewContactAcks returns a contact-acknowledgement registry backed by store.
func NewContactAcks(store RuntimeStore) *ContactAcks {
	return &ContactAcks{store: store}
}

// Load returns the acknowledged contact updated_at values for one peer.
func (a *ContactAcks) Load(
	accountID types.GhostID,
	peer types.PeerID,
) (map[types.GhostID]int64, error) {
	value, ok, err := a.store.LoadRuntime(ackedKey(accountID, peer))
	if err != nil || !ok {
		return make(map[types.GhostID]int64), err
	}
	acked := make(ackedTimes)
	if err := json.Unmarshal(value, &acked); err != nil {
		return nil, fmt.Errorf("failed to unmarshal contact sync acks: %w", err)
	}
	return acked, nil
}

// Register records that peer has acknowledged contact id at updatedAt
// (UnixNano).
func (a *ContactAcks) Register(
	accountID types.GhostID,
	peer types.PeerID,
	id types.GhostID,
	updatedAt int64,
) error {
	return a.store.UpdateRuntime(
		ackedKey(accountID, peer),
		func(value []byte, found bool) ([]byte, bool, error) {
			acked := make(ackedTimes)
			if found {
				if err := json.Unmarshal(value, &acked); err != nil {
					return nil, false, fmt.Errorf("failed to unmarshal contact sync acks: %w", err)
				}
			}
			if updatedAt <= acked[id] {
				return nil, false, nil
			}
			acked[id] = updatedAt
			data, err := json.Marshal(acked)
			if err != nil {
				return nil, false, fmt.Errorf("failed to marshal contact sync acks: %w", err)
			}
			return data, true, nil
		},
	)
}

func ackedKey(accountID types.GhostID, peer types.PeerID) string {
	return contactAcksPrefix + string(accountID) + ":" + string(peer)
}
