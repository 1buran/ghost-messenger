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

// RosterHTML renders the roster list the client shows: every contact of the
// service but the node itself, the ones connected right now marked online, and a
// bot with the command spec it serves. A contact queued for removal is hidden:
// its row goes away as soon as the removal is staged, while the stored data
// waits for the peer to confirm.
//
// Two callers render the same list: the model below, which pushes it over the
// stream when it changes, and the handler a client asks for it with when it has
// just connected. The stream carries updates, not the state, so a client that
// arrives after the last change — a WebView rebuilt after the Android task was
// swiped away — would otherwise see an empty roster.
func RosterHTML(roster *contacts.Service, peers, bots []types.PeerID, ignore types.GhostID) []byte {
	online := make(map[types.GhostID]bool, len(peers)+len(bots))
	for _, peerID := range bots {
		online[roster.ID(peerID)] = true
	}
	for _, peerID := range peers {
		online[roster.ID(peerID)] = true
	}

	buf := buffers.Get().(*bytes.Buffer)
	defer buffers.Put(buf)

	buf.Reset()

	for contact := range roster.All() {
		if contact.ID == ignore || roster.RmbotPending(contact.ID) {
			continue
		}

		if contact.Bot {
			spec := roster.LoadBotSpec(contact.ID)
			buf.Write(htmlpart.ContactBot(contact.ID, contact.Alias, spec, online[contact.ID]))
			continue
		}

		buf.Write(htmlpart.ContactUser(contact.ID, contact.Alias, online[contact.ID]))
	}

	res := make([]byte, buf.Len())
	copy(res, buf.Bytes())
	return res
}

// refresh stores the contacts that just connected and pushes the list when it
// has changed since the last push.
func (m *RosterModel) refresh() {
	peers, bots := m.dis.ConnectedPeers()

	// Bots come first on purpose. A bot serves the bot protocol and the message
	// protocol both, so it arrives in both lists, and `Add` only applies to a
	// contact that is not saved yet — it also rewrites the alias, so it must not
	// be re-applied. Storing the peers first therefore turned a bot into a plain
	// contact that could never be upgraded, and a plain contact gets no command
	// menu in the UI. A contact that turns out to be a bot is flagged in place.
	for _, peerID := range bots {
		id := m.roster.ID(peerID)

		switch {
		case !m.roster.Saved(id):
			_ = m.roster.Add(peerID, true)
		case !m.roster.Bot(id):
			m.roster.SetBot(id)
		}
	}

	for _, peerID := range peers {
		id := m.roster.ID(peerID)
		if !m.roster.Saved(id) {
			_ = m.roster.Add(peerID, false)
		}
	}

	html := RosterHTML(m.roster, peers, bots, m.ignore)
	if len(html) == 0 {
		return
	}

	h := fnv.New64a()
	_, _ = h.Write(html)

	hash := h.Sum64()
	if hash == m.lastUpdate {
		return
	}
	m.lastUpdate = hash
	m.notify.NotifyContactsUpdate(html)
}
