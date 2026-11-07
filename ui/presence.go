// This file owns contact presence: it diffs the connected contacts and emits
// one rendered row per change.

package ui

import (
	"errors"
	"sort"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/types"
)

// PresenceMonitor watches connected contacts and publishes pointwise presence
// rows. It implements core.Model.
type PresenceMonitor struct {
	peers  peerSource
	roster *contacts.Service
	notify PresenceNotifier
	online map[types.GhostID]bool
}

type presenceScan struct {
	online map[types.GhostID]bool
}

type presenceChange struct {
	id     types.GhostID
	online bool
}

// NewPresenceMonitor returns a PresenceMonitor or an error when a required
// dependency is nil.
func NewPresenceMonitor(
	peers peerSource,
	roster *contacts.Service,
	notify PresenceNotifier,
) (*PresenceMonitor, error) {
	switch {
	case peers == nil:
		return nil, errors.New("peer source is nil")
	case roster == nil:
		return nil, errors.New("roster is nil")
	case notify == nil:
		return nil, errors.New("presence notifier is nil")
	}
	return &PresenceMonitor{
		peers:  peers,
		roster: roster,
		notify: notify,
		online: make(map[types.GhostID]bool),
	}, nil
}

// Update implements core.Model.
func (m *PresenceMonitor) Update(msg core.Msg) core.Effect {
	switch msg := msg.(type) {
	case core.Timer:
		if msg.Label != PresenceRefreshInterval {
			return nil
		}
		return m.scan()

	case PresenceRefresh:
		return m.scan()

	case presenceScan:
		changes := m.detectChanges(msg.online)
		m.online = msg.online
		if len(changes) == 0 {
			return nil
		}
		return func() core.Msg {
			for _, change := range changes {
				if !m.roster.Saved(change.id) {
					continue
				}
				bot := m.roster.Bot(change.id)
				var spec string
				if bot {
					spec = string(m.roster.LoadBotSpec(change.id))
				}
				m.notify.NotifyPresence(renderTemplate("contact", ContactView{
					ID:     change.id,
					Alias:  m.roster.Alias(change.id),
					Tags:   contactTags(m.roster, change.id),
					Online: change.online,
					Bot:    bot,
					Spec:   spec,
					OOB:    true,
				}))
			}
			return nil
		}
	}
	return nil
}

func (m *PresenceMonitor) scan() core.Effect {
	return func() core.Msg {
		peers, bots := m.peers.ConnectedPeers()
		online := make(map[types.GhostID]bool)
		for _, peerID := range append(append([]types.PeerID(nil), peers...), bots...) {
			id := m.roster.ID(peerID)
			if id != "" && m.roster.Saved(id) {
				online[id] = true
			}
		}
		return presenceScan{online: online}
	}
}

func (m *PresenceMonitor) detectChanges(next map[types.GhostID]bool) []presenceChange {
	changes := make([]presenceChange, 0)
	for id, online := range next {
		if !m.online[id] {
			changes = append(changes, presenceChange{id: id, online: online})
		}
	}
	for id := range m.online {
		if !next[id] {
			changes = append(changes, presenceChange{id: id, online: false})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].id < changes[j].id })
	return changes
}
