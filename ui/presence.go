// This file owns the UI rendering of the presence signals.

package ui

import (
	"errors"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/presence"
	"github.com/1buran/ghost-messenger/types"
)

// ProtocolDiscovery reports whether a node serves the typed bot protocol.
type ProtocolDiscovery interface {
	SupportsBot(node types.PeerID) bool
}

// PresenceView renders one contact row per presence change. It implements
// core.Model.
type PresenceView struct {
	roster    *contacts.Service
	protocols ProtocolDiscovery
	notify    PresenceNotifier
}

// NewPresenceView returns a PresenceView or an error when a required
// dependency is nil.
func NewPresenceView(
	roster *contacts.Service,
	protocols ProtocolDiscovery,
	notify PresenceNotifier,
) (*PresenceView, error) {
	switch {
	case roster == nil:
		return nil, errors.New("roster is nil")
	case protocols == nil:
		return nil, errors.New("protocol discovery is nil")
	case notify == nil:
		return nil, errors.New("presence notifier is nil")
	}
	return &PresenceView{roster: roster, protocols: protocols, notify: notify}, nil
}

// Update implements core.Model.
func (m *PresenceView) Update(msg core.Msg) core.Effect {
	changes, ok := msg.(presence.Changes)
	if !ok {
		return nil
	}
	return m.render(changes)
}

// render publishes one presence row per change.
func (m *PresenceView) render(changes presence.Changes) core.Effect {
	if len(changes) == 0 {
		return nil
	}
	return func() core.Msg {
		for _, change := range changes {
			if !m.roster.Saved(change.Peer) {
				continue
			}
			bot := m.roster.Bot(change.Peer) ||
				m.protocols.SupportsBot(m.roster.PeerID(change.Peer))
			m.notify.NotifyPresence(renderTemplate("contact", ContactView{
				ID:     change.Peer,
				Alias:  m.roster.Alias(change.Peer),
				Tags:   contactTags(m.roster, change.Peer),
				Online: change.Online,
				Bot:    bot,
				OOB:    true,
			}))
		}
		return nil
	}
}
