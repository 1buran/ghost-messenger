//go:build integration

package integration

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/types"
)

// world is the in-memory network behind the fake nodes: accounts exchange
// contacts and messages directly, without libp2p or a DHT.
type world struct {
	accounts []*account
	seq      atomic.Uint64
}

func newWorld() *world {
	return &world{}
}

func (w *world) addAccount(t *testing.T, alias string) *account {
	t.Helper()

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate account key: %v", err)
	}
	id, err := identity.AccountID(priv.GetPublic())
	if err != nil {
		t.Fatalf("failed to derive account id: %v", err)
	}
	node, err := identity.DevicePeerID(priv.GetPublic())
	if err != nil {
		t.Fatalf("failed to derive node id: %v", err)
	}
	pub, err := crypto.MarshalPublicKey(priv.GetPublic())
	if err != nil {
		t.Fatalf("failed to marshal account key: %v", err)
	}

	a := &account{
		world:      w,
		alias:      alias,
		id:         id,
		node:       node,
		pub:        pub,
		onboarding: newFakeOnboarding(),
		contacts: newContactsBook(contact{
			id:    id,
			alias: alias,
			node:  node,
		}, pub),
		messages: newMessageStore(),
		events:   newEventHub(),
		inbox:    newMeetInbox(),
	}
	w.accounts = append(w.accounts, a)
	return a
}

func (w *world) byID(id types.GhostID) *account {
	for _, a := range w.accounts {
		if a.id == id {
			return a
		}
	}
	return nil
}

func (w *world) byNode(node types.PeerID) *account {
	for _, a := range w.accounts {
		if a.node == node {
			return a
		}
	}
	return nil
}

func (w *world) nextMessageID() string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", w.seq.Add(1))
}

func (w *world) send(from *account, toID types.GhostID, text string) {
	to := w.byID(toID)
	if to == nil {
		return
	}

	now := time.Now()
	id := w.nextMessageID()
	from.messages.add(id, toID, messages.Outgoing, messages.WaitForAck, from.id, text, now)
	to.messages.add(id, from.id, messages.Incoming, messages.Received, from.id, text, now)

	from.events.publish(sse.SSEMessage{
		Type: sse.SendMsg,
		Text: htmlpart.MessageTo(
			id, htmlpart.TextHTML(text), toID, from.contacts.Alias(toID), now, false, false, "",
		),
	}.Bytes())
	to.events.publish(sse.SSEMessage{
		Type: sse.RecvMsg,
		Text: htmlpart.MessageFrom(
			id, htmlpart.TextHTML(text), from.id, to.contacts.Alias(from.id), now, "",
		),
	}.Bytes())

	from.messages.markDelivered(id)
	from.events.publish(sse.SSEMessage{Type: sse.AcknMsg, Text: []byte(id)}.Bytes())
}

// meetRequester simulates the peer accepting an add-contact MEET: the target
// gets the sender in its roster and refreshes the contact list.
type meetRequester struct {
	from *account
}

func (m meetRequester) Request(node types.PeerID) error {
	target := m.from.world.byNode(node)
	if target == nil {
		return errors.New("node is not a test account")
	}
	target.inbox.add(incomingMeet{
		id:    m.from.id,
		alias: m.from.alias,
		node:  m.from.node,
		pub:   append([]byte(nil), m.from.pub...),
	})
	target.events.publish(sse.SSEMessage{
		Type: sse.PromptMeetMsg,
		Text: htmlpart.MeetRequest(m.from.id, m.from.alias),
	}.Bytes())
	return nil
}

type sendModel struct {
	from *account
}

func (m sendModel) Update(msg core.Msg) core.Effect {
	out, ok := msg.(messages.OutgoingText)
	if !ok {
		return nil
	}
	return func() core.Msg {
		m.from.world.send(m.from, out.To, out.Text)
		return nil
	}
}

// eventHub fans one account's SSE frames out to its open browser pages.
type eventHub struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

func newEventHub() *eventHub {
	return &eventHub{subs: make(map[chan []byte]struct{})}
}

func (h *eventHub) subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()

	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

func (h *eventHub) publish(frame []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for ch := range h.subs {
		select {
		case ch <- frame:
		default:
		}
	}
}
