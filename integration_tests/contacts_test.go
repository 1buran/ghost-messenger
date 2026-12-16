//go:build integration

package integration

import (
	"slices"
	"sort"
	"sync"

	"github.com/1buran/ghost-messenger/types"
)

type contact struct {
	id    types.GhostID
	alias string
	node  types.PeerID
}

// contactsBook is an in-memory implementation of the roster interfaces the
// real handlers use. Each account owns one book.
type contactsBook struct {
	mu      sync.Mutex
	self    contact
	selfPub []byte
	peers   map[types.GhostID]contact
	pubs    map[types.GhostID][]byte
	tags    map[types.GhostID][]string
}

func newContactsBook(self contact, pub []byte) *contactsBook {
	return &contactsBook{
		self:    self,
		selfPub: append([]byte(nil), pub...),
		peers:   make(map[types.GhostID]contact),
		pubs:    make(map[types.GhostID][]byte),
		tags:    make(map[types.GhostID][]string),
	}
}

func (b *contactsBook) Alias(id types.GhostID) string {
	b.mu.Lock()
	defer b.mu.Unlock()

	if id == b.self.id {
		return b.self.alias
	}
	if peer, ok := b.peers[id]; ok && peer.alias != "" {
		return peer.alias
	}
	return "ghost-" + string(id)
}

func (b *contactsBook) Saved(id types.GhostID) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	_, ok := b.peers[id]
	return ok
}

func (b *contactsBook) Bot(types.GhostID) bool { return false }

func (b *contactsBook) PeerID(id types.GhostID) types.PeerID {
	b.mu.Lock()
	defer b.mu.Unlock()

	if id == b.self.id {
		return b.self.node
	}
	return b.peers[id].node
}

func (b *contactsBook) LoadBotSpec(types.GhostID) []byte { return nil }

func (b *contactsBook) AccountPub(id types.GhostID) ([]byte, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if id == b.self.id {
		return append([]byte(nil), b.selfPub...), true, nil
	}
	if _, ok := b.peers[id]; !ok {
		return nil, false, nil
	}
	pub := b.pubs[id]
	if len(pub) == 0 {
		return nil, false, nil
	}
	return append([]byte(nil), pub...), true, nil
}

func (b *contactsBook) Add(id types.GhostID, node types.PeerID, _ bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	peer, ok := b.peers[id]
	if !ok {
		peer = contact{id: id, alias: "ghost-" + string(id)}
	}
	peer.node = node
	b.peers[id] = peer
	return nil
}

func (b *contactsBook) PinAccount(id types.GhostID, pub []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.pubs[id] = append([]byte(nil), pub...)
	return nil
}

func (b *contactsBook) SetAlias(id types.GhostID, alias string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if id == b.self.id {
		b.self.alias = alias
		return
	}
	peer, ok := b.peers[id]
	if !ok {
		peer = contact{id: id}
	}
	peer.alias = alias
	b.peers[id] = peer
}

func (b *contactsBook) Delete(id types.GhostID) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.peers, id)
	delete(b.pubs, id)
	delete(b.tags, id)
	return nil
}

func (b *contactsBook) Tags(id types.GhostID) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return append([]string(nil), b.tags[id]...), nil
}

func (b *contactsBook) AddTag(id types.GhostID, tag string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if slices.Contains(b.tags[id], tag) {
		return nil
	}
	b.tags[id] = append(b.tags[id], tag)
	return nil
}

func (b *contactsBook) DeleteTag(id types.GhostID, tag string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.tags[id] = slices.DeleteFunc(b.tags[id], func(item string) bool {
		return item == tag
	})
	return nil
}

func (b *contactsBook) Stage(types.GhostID) error { return nil }

func (b *contactsBook) list() []contact {
	b.mu.Lock()
	defer b.mu.Unlock()

	peers := make([]contact, 0, len(b.peers))
	for _, peer := range b.peers {
		peers = append(peers, peer)
	}
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].alias != peers[j].alias {
			return peers[i].alias < peers[j].alias
		}
		return peers[i].id < peers[j].id
	})
	return peers
}
