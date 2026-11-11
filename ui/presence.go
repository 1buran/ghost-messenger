// This file owns the UI rendering of the presence signals.

package ui

import (
	"errors"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/presence"
)

// PresenceView renders one contact row per presence change. It implements
// core.Model.
type PresenceView struct {
	roster *contacts.Service
	notify PresenceNotifier
}

// NewPresenceView returns a PresenceView or an error when a required
// dependency is nil.
func NewPresenceView(roster *contacts.Service, notify PresenceNotifier) (*PresenceView, error) {
	switch {
	case roster == nil:
		return nil, errors.New("roster is nil")
	case notify == nil:
		return nil, errors.New("presence notifier is nil")
	}
	return &PresenceView{roster: roster, notify: notify}, nil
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
			bot := m.roster.Bot(change.Peer)
			var spec string
			if bot {
				spec = string(m.roster.LoadBotSpec(change.Peer))
			}
			m.notify.NotifyPresence(renderTemplate("contact", ContactView{
				ID:     change.Peer,
				Alias:  m.roster.Alias(change.Peer),
				Tags:   contactTags(m.roster, change.Peer),
				Online: change.Online,
				Bot:    bot,
				Spec:   spec,
				OOB:    true,
			}))
		}
		return nil
	}
}
