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
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/1buran/ghost-messenger/ghost/types"
)

type RosterMonitor struct {
	dis    *node.Discovery
	roster *contacts.Service

	ctx    context.Context
	cancel context.CancelFunc

	lastUpdate uint64 // hash of last update

	apr bool // add new peer to roster
}

func NewRosterMonitor(d *node.Discovery, r *contacts.Service) *RosterMonitor {
	mon := &RosterMonitor{dis: d, roster: r, apr: true}
	mon.ctx, mon.cancel = context.WithCancel(context.Background())
	return mon
}

func (r RosterMonitor) Stop() { r.cancel() }

func (r RosterMonitor) Start(ignoreMyID types.GhostID) {
	go func() {
		for {
			select {
			case <-r.ctx.Done():
				return
			default:
				r.update(ignoreMyID)
			}
			time.Sleep(15 * time.Second)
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

		h.Write(html)
		buf.Write(html)
	}

	if buf.Len() > 0 {
		hash := h.Sum64()
		if hash != r.lastUpdate {
			res := make([]byte, buf.Len())
			copy(res, buf.Bytes())
			sse.NotifyAboutContactsUpdate(res)
			r.lastUpdate = hash
		}
	}
}
