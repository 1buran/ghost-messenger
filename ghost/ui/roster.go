package ui

import (
	"bytes"
	"hash/fnv"
	"sync"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/core"
	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/types"
)

// Notifier is the UI notification contract used by the roster model.
type Notifier interface {
	NotifyContactsUpdate(text []byte)
}

// RosterMonitorWakeUp asks RosterModel to refresh the roster and then wait
// for the next timer tick.
type RosterMonitorWakeUp core.Timer

// RosterModel refreshes the roster UI on RosterMonitorWakeUp messages. It
// implements core.Model.
type RosterModel struct {
	dis    *node.Discovery
	roster *contacts.Service
	notify Notifier
	ignore types.GhostID

	lastUpdate uint64 // hash of last rendered update
}

// NewRosterModel returns a RosterModel.
func NewRosterModel(d *node.Discovery, r *contacts.Service, notifier Notifier, ignore types.GhostID) *RosterModel {
	return &RosterModel{dis: d, roster: r, notify: notifier, ignore: ignore}
}

// Update implements core.Model.
func (m *RosterModel) Update(msg core.Msg) core.Effect {
	w, ok := msg.(RosterMonitorWakeUp)
	if !ok {
		return nil
	}
	return func() core.Msg {
		m.refresh()
		<-w.Tick
		return w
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

	for _, peerID := range peers {
		id := m.roster.ID(peerID)
		online[id] = true
		if !m.roster.Saved(id) {
			_ = m.roster.Add(peerID, false)
		}
	}

	for _, peerID := range bots {
		id := m.roster.ID(peerID)
		online[id] = true
		if !m.roster.Saved(id) {
			_ = m.roster.Add(peerID, true)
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
