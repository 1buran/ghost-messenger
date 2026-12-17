//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"fmt"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/types"
)

// world is the in-memory network behind the test accounts: protocol payloads
// are delivered directly to the target account without libp2p or a DHT. Every
// account runs the real storage, contacts, handshake, chat, messages and SSE
// services; only the transport and onboarding switch are fake.
type world struct {
	accounts []*account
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
		events:     newEventHub(),
	}
	w.accounts = append(w.accounts, a)
	return a
}

func (w *world) byNode(node types.PeerID) *account {
	for _, a := range w.accounts {
		if a.node == node {
			return a
		}
	}
	return nil
}

// deliver hands one protocol payload to the account at node. It mirrors the
// real stream handler's output: the recipient dispatcher gets the same
// *protocol.Incoming the router, save model, reaction model and ACK model
// consume in production.
func (w *world) deliver(from *account, payload []byte, to types.PeerID) error {
	target := w.byNode(to)
	if target == nil {
		return fmt.Errorf("unknown peer %q", to)
	}
	if target.dispatcher == nil {
		return fmt.Errorf("peer %q is not started", to)
	}
	fromPeer, err := from.node.Decode()
	if err != nil {
		return fmt.Errorf("failed to decode sender peer: %w", err)
	}

	msg := new(protocol.GhostMessage)
	if err := proto.Unmarshal(payload, msg); err != nil {
		return fmt.Errorf("failed to decode protocol message: %w", err)
	}
	target.dispatcher.Dispatch(&protocol.Incoming{
		Message: msg,
		Payload: append([]byte(nil), payload...),
		Peer:    fromPeer,
	})
	return nil
}

// worldChannel is the fake chat.Channel: it delivers protocol payloads to the
// target account instead of opening libp2p streams.
type worldChannel struct {
	from *account
}

func (c worldChannel) Send(_ context.Context, payload []byte, to types.PeerID) error {
	return c.from.world.deliver(c.from, payload, to)
}

func (c worldChannel) SendSigned(_ context.Context, payload, _ []byte, to types.PeerID) error {
	return c.from.world.deliver(c.from, payload, to)
}

func (c worldChannel) Sign([]byte) ([]byte, error) {
	return nil, nil
}

// worldConnector is the fake handshake.Connector: every test account is
// reachable, so Connect only verifies that the peer exists in the world.
type worldConnector struct {
	from *account
}

func (c worldConnector) Connect(_ context.Context, node types.PeerID) error {
	if c.from.world.byNode(node) == nil {
		return fmt.Errorf("unknown peer %q", node)
	}
	return nil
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

// sseFrames is the per-account replacement for sse.SSEMessage: production
// forwards frames to the global SSE channel, while the integration accounts
// publish them to their own browser event hub.
type sseFrames struct {
	hub *eventHub
}

func (m sseFrames) Update(msg core.Msg) core.Effect {
	frame, ok := msg.(sse.SSEMessage)
	if !ok {
		return nil
	}
	return func() core.Msg {
		m.hub.publish(frame.Bytes())
		return nil
	}
}
