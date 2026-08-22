package ui

import (
	"bytes"
	"context"
	"hash/fnv"
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/types"
)

// Notifier is the UI notification contract used by the roster monitor.
type Notifier interface {
	NotifyContactsUpdate(text []byte)
}

type RosterMonitor struct {
	dis    *node.Discovery
	roster *contacts.Service
	notify Notifier

	lastUpdate uint64 // hash of last update

	apr bool // add new peer to roster
}

func NewRosterMonitor(d *node.Discovery, r *contacts.Service, notifier Notifier) *RosterMonitor {
	return &RosterMonitor{dis: d, roster: r, notify: notifier, apr: true}
}

func (r *RosterMonitor) Start(ctx context.Context, ignoreMyID types.GhostID) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
				r.update(ignoreMyID)
			}
			time.Sleep(15 * time.Second) // todo: not interruptible by ctx; use a timer/ticker in the select above
		}
	}()
}

var buffers = sync.Pool{
	New: func() any {
		b := new(bytes.Buffer)
		b.Grow(1024)
		return b
	},
}

func (r *RosterMonitor) update(ignored types.GhostID) {
	online := make(map[types.GhostID]bool)
	peers, bots := r.dis.ConnectedPeers()

	for _, peerID := range peers {
		id := r.roster.ID(peerID)
		online[id] = true
		if r.apr && !r.roster.Saved(id) {
			_ = r.roster.Add(peerID, false)
		}
	}

	for _, peerID := range bots {
		id := r.roster.ID(peerID)
		online[id] = true
		if r.apr && !r.roster.Saved(id) {
			_ = r.roster.Add(peerID, true)
		}
	}

	h := fnv.New64a()
	buf := buffers.Get().(*bytes.Buffer)
	defer buffers.Put(buf)

	buf.Reset()

	for contact := range r.roster.All() {
		if contact.ID == ignored {
			continue
		}

		var html []byte
		if contact.Bot {
			spec := r.roster.LoadBotSpec(contact.ID)
			html = htmlpart.ContactBot(contact.ID, contact.Alias, spec, online[contact.ID])
		} else {
			html = htmlpart.ContactUser(contact.ID, contact.Alias, online[contact.ID])
		}

		_, _ = h.Write(html)
		buf.Write(html)
	}

	if buf.Len() > 0 {
		hash := h.Sum64()
		if hash != r.lastUpdate {
			res := make([]byte, buf.Len())
			copy(res, buf.Bytes())
			r.notify.NotifyContactsUpdate(res)
			r.lastUpdate = hash
		}
	}
}
