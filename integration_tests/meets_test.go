//go:build integration

package integration

import (
	"bytes"
	"sync"

	"github.com/1buran/ghost-messenger/handshake"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
	"github.com/1buran/ghost-messenger/ui"
)

type incomingMeet struct {
	id    types.GhostID
	alias string
	node  types.PeerID
	pub   []byte
}

type meetInbox struct {
	mu    sync.Mutex
	items []incomingMeet
}

func newMeetInbox() *meetInbox {
	return &meetInbox{}
}

func (b *meetInbox) add(item incomingMeet) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for i := range b.items {
		if b.items[i].id == item.id {
			b.items[i] = item
			return
		}
	}
	b.items = append(b.items, item)
}

func (b *meetInbox) next() (incomingMeet, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(b.items) == 0 {
		return incomingMeet{}, false
	}
	return b.items[0], true
}

func (b *meetInbox) take(id types.GhostID) (incomingMeet, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for i, item := range b.items {
		if item.id != id {
			continue
		}
		b.items = append(b.items[:i], b.items[i+1:]...)
		return item, true
	}
	return incomingMeet{}, false
}

// NextIncoming implements handlers.PendingMeetSource and
// handlers.MeetAnswerer.
func (a *account) NextIncoming() (types.GhostID, string, bool) {
	item, ok := a.inbox.next()
	if !ok {
		return "", "", false
	}
	return item.id, item.alias, true
}

// AcceptIncoming implements handlers.MeetAnswerer: it saves the requester as
// a contact, exactly like the real handshake does when the user presses Accept.
func (a *account) AcceptIncoming(id types.GhostID) error {
	item, ok := a.inbox.take(id)
	if !ok {
		return handshake.ErrNoMeetRequest
	}
	if err := a.contacts.PinAccount(item.id, item.pub); err != nil {
		return err
	}
	if err := a.contacts.Add(item.id, item.node, false); err != nil {
		return err
	}
	a.contacts.SetAlias(item.id, item.alias)
	a.world.meetNotice(item.id, a.alias+" accepted your meet request")
	return nil
}

// DeclineIncoming implements handlers.MeetAnswerer.
func (a *account) DeclineIncoming(id types.GhostID) error {
	item, ok := a.inbox.take(id)
	if !ok {
		return nil
	}
	a.world.meetNotice(item.id, a.alias+" declined your meet request")
	return nil
}

// Pending implements handlers.PendingRenderer for the PENDING MEETS panel.
func (a *account) Pending() []byte {
	a.inbox.mu.Lock()
	rows := make([]ui.PendingMeetView, 0, len(a.inbox.items))
	for _, item := range a.inbox.items {
		rows = append(rows, ui.PendingMeetView{ID: item.id, Alias: item.alias})
	}
	a.inbox.mu.Unlock()

	var buf bytes.Buffer
	if err := templates.UI.ExecuteTemplate(&buf, "pending-list", rows); err != nil {
		return nil
	}
	return buf.Bytes()
}

func (w *world) meetNotice(id types.GhostID, text string) {
	target := w.byID(id)
	if target == nil {
		return
	}
	target.events.publish(sse.SSEMessage{
		Type: sse.MeetMsg,
		Text: htmlpart.MessageMeet(text),
	}.Bytes())
}
