package ui

import (
	"bytes"
	"hash/fnv"
	"sync"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/types"
)

// Notifier is the UI notification contract used by the roster model.
type Notifier interface {
	NotifyContactsUpdate(text []byte)
}

// peerSource reports the peers and the bots that are connected right now.
type peerSource interface {
	ConnectedPeers() (peers, bots []types.PeerID)
}

// RosterRefreshInterval is the core.Timer label that wakes RosterModel up.
const RosterRefreshInterval = "every15s"

// RosterModel refreshes the roster UI on its timer messages. It implements
// core.Model.
type RosterModel struct {
	dis    peerSource
	roster *contacts.Service
	notify Notifier
	ignore types.GhostID

	lastUpdate uint64 // hash of last rendered update
}

// NewRosterModel returns a RosterModel.
func NewRosterModel(d peerSource, r *contacts.Service, notifier Notifier, ignore types.GhostID) *RosterModel {
	return &RosterModel{dis: d, roster: r, notify: notifier, ignore: ignore}
}

// Update implements core.Model.
func (m *RosterModel) Update(msg core.Msg) core.Effect {
	t, ok := msg.(core.Timer)
	if !ok || t.Label != RosterRefreshInterval {
		return nil
	}
	return func() core.Msg {
		m.refresh()
		return nil
	}
}

var buffers = sync.Pool{
	New: func() any {
		b := new(bytes.Buffer)
		b.Grow(1024)
		return b
	},
}

func (m *RosterModel) refresh() {
	online := make(map[types.GhostID]bool)
	peers, bots := m.dis.ConnectedPeers()

	// Bots come first on purpose. A bot serves the bot protocol and the message
	// protocol both, so it arrives in both lists, and `Add` only applies to a
	// contact that is not saved yet — it also rewrites the alias, so it must not
	// be re-applied. Storing the peers first therefore turned a bot into a plain
	// contact that could never be upgraded, and a plain contact gets no command
	// menu in the UI. A contact that turns out to be a bot is flagged in place.
	for _, peerID := range bots {
		id := m.roster.ID(peerID)
		online[id] = true

		switch {
		case !m.roster.Saved(id):
			_ = m.roster.Add(peerID, true)
		case !m.roster.Bot(id):
			m.roster.SetBot(id)
		}
	}

	for _, peerID := range peers {
		id := m.roster.ID(peerID)
		online[id] = true
		if !m.roster.Saved(id) {
			_ = m.roster.Add(peerID, false)
		}
	}

	h := fnv.New64a()
	buf := buffers.Get().(*bytes.Buffer)
	defer buffers.Put(buf)

	buf.Reset()

	for contact := range m.roster.All() {
		if contact.ID == m.ignore {
			continue
		}

		var html []byte
		if contact.Bot {
			spec := m.roster.LoadBotSpec(contact.ID)
			html = htmlpart.ContactBot(contact.ID, contact.Alias, spec, online[contact.ID])
		} else {
			html = htmlpart.ContactUser(contact.ID, contact.Alias, online[contact.ID])
		}

		_, _ = h.Write(html)
		buf.Write(html)
	}

	if buf.Len() > 0 {
		hash := h.Sum64()
		if hash != m.lastUpdate {
			res := make([]byte, buf.Len())
			copy(res, buf.Bytes())
			m.notify.NotifyContactsUpdate(res)
			m.lastUpdate = hash
		}
	}
}
