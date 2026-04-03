package ui

import (
	"bytes"
	"context"
	"hash/fnv"
	"slices"
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/sse"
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

func (r RosterMonitor) Start(ignoreMyID string) {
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

func (r *RosterMonitor) update(ignored string) {
	online := make(map[string]bool)
	peers, bots := r.dis.ConnectedPeers()
	for _, id := range append(peers, bots...) {
		online[id] = true
		if r.apr {
			// todo: disable auto add new peers to roster, use manual add
			if _, ok := r.roster.Alias(id); !ok {
				short := contacts.PeerIDSuffix(id)
				alias := contacts.DefaultAlias(short)
				r.roster.SetAlias(id, alias)
				r.roster.SetShort(id, short)
				if slices.Index(bots, id) >= 0 {
					r.roster.SetBot(id)
				}
			}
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
		short := contacts.PeerIDSuffix(contact.ID)

		var html []byte
		if contact.Bot {
			spec := r.roster.LoadBotSpec(contact.ID)
			html = htmlpart.ContactBot(short, contact.Alias, spec, online[contact.ID])
		} else {
			html = htmlpart.ContactUser(short, contact.Alias, online[contact.ID])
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
