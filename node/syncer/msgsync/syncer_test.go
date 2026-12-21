package msgsync

import (
	"context"
	"crypto/rand"
	"iter"
	"sync"
	"testing"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	storemsglog "github.com/1buran/ghost-messenger/storage/msglog"
	"github.com/1buran/ghost-messenger/types"
)

type fakeSeenStore struct {
	seen    map[types.GhostID]map[storemsglog.OriginKey]uint64
	have    map[types.GhostID]storemsglog.HaveSet
	skipped map[storemsglog.OriginKey]uint64
}

func (f *fakeSeenStore) SeenVector(chat types.GhostID) (map[storemsglog.OriginKey]uint64, error) {
	return f.seen[chat], nil
}

func (f *fakeSeenStore) Have(chat types.GhostID, _ map[storemsglog.OriginKey]uint64) (storemsglog.HaveSet, error) {
	return f.have[chat], nil
}

func (f *fakeSeenStore) AppendWait(*protocol.GhostMessagesLog) error { return nil }

func (f *fakeSeenStore) MoveSeenUp(types.GhostID, storemsglog.OriginKey) (uint64, error) {
	return 0, nil
}

func (f *fakeSeenStore) SkipSeen(_ types.GhostID, origin storemsglog.OriginKey, seq uint64) error {
	if f.skipped == nil {
		f.skipped = make(map[storemsglog.OriginKey]uint64)
	}
	f.skipped[origin] = seq
	return nil
}

type fakeContacts struct {
	contacts []contacts.Contact
	saved    map[types.GhostID]bool
}

func (f fakeContacts) All() iter.Seq[contacts.Contact] {
	return func(yield func(contacts.Contact) bool) {
		for _, contact := range f.contacts {
			if !yield(contact) {
				return
			}
		}
	}
}

func (f fakeContacts) Saved(id types.GhostID) bool {
	return f.saved[id]
}

func TestPullChatsRotatesChats(t *testing.T) {
	t.Parallel()

	provider := newTestHost(t)
	consumer := newTestHost(t)
	connectHosts(t, consumer, provider)

	chatB := types.GhostID("account-a:account-b")
	chatC := types.GhostID("account-a:account-c")
	keyB, deviceB := newDeviceKey(t)
	keyC, deviceC := newDeviceKey(t)
	eventB1, _ := signedEvent(t, keyB, deviceB, string(chatB), "account-b", "b1", 1, 1)
	eventB2, _ := signedEvent(t, keyB, deviceB, string(chatB), "account-b", "b2", 1, 2)
	eventB3, _ := signedEvent(t, keyB, deviceB, string(chatB), "account-b", "b3", 1, 3)
	eventC1, _ := signedEvent(t, keyC, deviceC, string(chatC), "account-c", "c1", 2, 1)
	eventC2, _ := signedEvent(t, keyC, deviceC, string(chatC), "account-c", "c2", 2, 2)
	eventC3, _ := signedEvent(t, keyC, deviceC, string(chatC), "account-c", "c3", 2, 3)
	responses := map[types.GhostID][]*protocol.SyncMessagesResponse{
		chatB: {
			{Events: []*protocol.GhostMessagesLog{eventB1, eventB2}},
			{Events: []*protocol.GhostMessagesLog{eventB3}},
		},
		chatC: {
			{Events: []*protocol.GhostMessagesLog{eventC1, eventC2}},
			{Events: []*protocol.GhostMessagesLog{eventC3}},
		},
	}
	var mu sync.Mutex
	var requests []*protocol.SyncMessagesRequest
	provider.SetStreamHandler(protocol.SyncMessagesStreamID, func(stream network.Stream) {
		defer func() { _ = stream.Close() }()

		request, err := protocol.ReadSyncMessagesRequest(stream)
		if err != nil {
			return
		}
		mu.Lock()
		requests = append(requests, request)
		queued := responses[types.GhostID(request.GetChatId())]
		var response *protocol.SyncMessagesResponse
		if len(queued) > 0 {
			response = queued[0]
			responses[types.GhostID(request.GetChatId())] = queued[1:]
		}
		mu.Unlock()

		if response == nil {
			response = new(protocol.SyncMessagesResponse)
		}
		_, _ = protocol.WriteSyncMessagesResponse(stream, response)
	})

	var imported []string
	syncer := &Syncer{
		host:     consumer,
		account:  "account-a",
		store:    &fakeSeenStore{},
		contacts: fakeContacts{},
		devices: &fakeDevices{entries: map[types.PeerID]identity.Entry{
			deviceB: {AccountID: "account-b", DeviceID: deviceB, DevicePub: keyB.GetPublic()},
			deviceC: {AccountID: "account-c", DeviceID: deviceC, DevicePub: keyC.GetPublic()},
		}},
		handler: handlerFunc(func(chat types.GhostID, _ *protocol.GhostMessage, _ []byte) error {
			imported = append(imported, string(chat))
			return nil
		}),
		limit: 2,
	}

	_ = syncer.pullChats(context.Background(), "account-a", types.PeerID(provider.ID().String()),
		[]types.GhostID{"account-b", "account-c"})

	mu.Lock()
	gotRequests := append([]*protocol.SyncMessagesRequest(nil), requests...)
	mu.Unlock()
	if len(gotRequests) != 6 {
		t.Fatalf("❌ requests = %d, want 6", len(gotRequests))
	}
	wantChats := []string{
		string(chatB), string(chatC),
		string(chatB), string(chatC),
		string(chatB), string(chatC),
	}
	for i, request := range gotRequests {
		if request.GetChatId() != wantChats[i] {
			t.Fatalf("❌ request %d chat = %q, want %q", i, request.GetChatId(), wantChats[i])
		}
		if request.GetLimit() != 2 {
			t.Fatalf("❌ request %d limit = %d, want 2", i, request.GetLimit())
		}
	}
	if len(imported) != 6 {
		t.Fatalf("❌ imported = %d events, want 6", len(imported))
	}
}

func TestPullPageSkipsRevokedEvent(t *testing.T) {
	t.Parallel()

	provider := newTestHost(t)
	consumer := newTestHost(t)
	connectHosts(t, consumer, provider)

	chat := types.GhostID("account-a:account-b")
	validKey, validDevice := newDeviceKey(t)
	revokedKey, revokedDevice := newDeviceKey(t)
	revokedEvent, _ := signedEvent(t, revokedKey, revokedDevice, string(chat), "account-b", "revoked", 2, 1)
	validEvent, _ := signedEvent(t, validKey, validDevice, string(chat), "account-b", "visible", 1, 1)

	var once sync.Once
	provider.SetStreamHandler(protocol.SyncMessagesStreamID, func(stream network.Stream) {
		defer func() { _ = stream.Close() }()
		if _, err := protocol.ReadSyncMessagesRequest(stream); err != nil {
			return
		}
		response := new(protocol.SyncMessagesResponse)
		once.Do(func() {
			response.Events = []*protocol.GhostMessagesLog{revokedEvent, validEvent}
		})
		_, _ = protocol.WriteSyncMessagesResponse(stream, response)
	})

	store := &fakeSeenStore{}
	var imported []string
	syncer := &Syncer{
		host:    consumer,
		account: "account-a",
		store:   store,
		devices: &fakeDevices{
			entries: map[types.PeerID]identity.Entry{
				validDevice: {
					AccountID: "account-b",
					DeviceID:  validDevice,
					DevicePub: validKey.GetPublic(),
				},
			},
			blocked: map[types.PeerID]bool{revokedDevice: true},
		},
		handler: handlerFunc(func(_ types.GhostID, message *protocol.GhostMessage, _ []byte) error {
			imported = append(imported, message.GetText())
			return nil
		}),
		limit: 50,
	}

	stats := syncer.pullChats(context.Background(), "account-a", types.PeerID(provider.ID().String()),
		[]types.GhostID{"account-b"})
	if len(imported) != 1 || imported[0] != "visible" {
		t.Fatalf("❌ imported = %v, want visible event", imported)
	}
	origin := storemsglog.OriginKey{Account: "account-b", Device: revokedDevice, Gen: 2}
	if store.skipped[origin] != 1 {
		t.Fatalf("❌ skipped seen = %d, want 1", store.skipped[origin])
	}
	if stats.events != 1 {
		t.Fatalf("❌ applied events = %d, want 1", stats.events)
	}
}

func TestSyncAllForPullsAccountChats(t *testing.T) {
	t.Parallel()

	provider := newTestHost(t)
	consumer := newTestHost(t)
	connectHosts(t, consumer, provider)

	key, device := newDeviceKey(t)
	event, _ := signedEvent(t, key, device, "account-a:account-b", "account-a", "hello", 1, 1)
	var once sync.Once
	provider.SetStreamHandler(protocol.SyncMessagesStreamID, func(stream network.Stream) {
		defer func() { _ = stream.Close() }()
		if _, err := protocol.ReadSyncMessagesRequest(stream); err != nil {
			return
		}
		response := new(protocol.SyncMessagesResponse)
		once.Do(func() {
			response.Events = []*protocol.GhostMessagesLog{event}
		})
		_, _ = protocol.WriteSyncMessagesResponse(stream, response)
	})

	imported := 0
	syncer := &Syncer{
		host:     consumer,
		account:  "account-a",
		store:    &fakeSeenStore{},
		contacts: fakeContacts{contacts: []contacts.Contact{{ID: "account-b"}}},
		devices: &fakeDevices{entries: map[types.PeerID]identity.Entry{
			types.PeerID(provider.ID().String()): {
				AccountID: "account-a",
				DeviceID:  device,
				DevicePub: key.GetPublic(),
			},
			device: {
				AccountID: "account-a",
				DeviceID:  device,
				DevicePub: key.GetPublic(),
			},
		}},
		handler: handlerFunc(func(types.GhostID, *protocol.GhostMessage, []byte) error {
			imported++
			return nil
		}),
		limit: 50,
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	syncer.triggers = make(chan syncRequest, 1)
	go syncer.run(ctx)

	total, err := syncer.SyncAllFor(ctx, "account-a", types.PeerID(provider.ID().String()))
	if err != nil {
		t.Fatalf("❌ SyncAll() error = %v", err)
	}
	if total != 1 || imported != 1 {
		t.Fatalf("❌ SyncAll() = %d events, imported %d, want 1", total, imported)
	}
}

func TestChatsForProviderAccount(t *testing.T) {
	t.Parallel()

	contactsList := []contacts.Contact{{ID: "account-b"}, {ID: "account-c"}}
	syncer := &Syncer{
		account:  "account-a",
		contacts: fakeContacts{contacts: contactsList, saved: map[types.GhostID]bool{"account-b": true}},
	}

	if got := syncer.chatsFor("account-a"); len(got) != 2 || got[0] != "account-b" || got[1] != "account-c" {
		t.Fatalf("❌ own chats = %v, want account-b and account-c", got)
	}
	if got := syncer.chatsFor("account-b"); len(got) != 1 || got[0] != "account-b" {
		t.Fatalf("❌ contact chats = %v, want account-b", got)
	}
	if got := syncer.chatsFor("account-d"); len(got) != 0 {
		t.Fatalf("❌ unknown chats = %v, want none", got)
	}
}

func TestTriggerFiltersPeers(t *testing.T) {
	t.Parallel()

	const (
		ownDevice     types.PeerID = "own-device"
		contactDevice types.PeerID = "contact-device"
		unsavedDevice types.PeerID = "unsaved-device"
		stranger      types.PeerID = "stranger"
	)
	syncer := &Syncer{
		account: "account-a",
		contacts: fakeContacts{
			contacts: []contacts.Contact{{ID: "account-b"}},
			saved:    map[types.GhostID]bool{"account-b": true},
		},
		devices: &fakeDevices{entries: map[types.PeerID]identity.Entry{
			ownDevice:     {AccountID: "account-a"},
			contactDevice: {AccountID: "account-b"},
			unsavedDevice: {AccountID: "account-c"},
		}},
		triggers: make(chan syncRequest, 4),
	}

	syncer.trigger(stranger)
	syncer.trigger(unsavedDevice)
	if got := len(syncer.triggers); got != 0 {
		t.Fatalf("❌ triggers for irrelevant peers = %d, want 0", got)
	}

	syncer.trigger(ownDevice)
	syncer.trigger(contactDevice)
	if got := len(syncer.triggers); got != 2 {
		t.Fatalf("❌ verified triggers = %d, want 2", got)
	}
	if got := <-syncer.triggers; got.provider != ownDevice || got.chat != "" {
		t.Fatalf("❌ first request = %+v, want full pass for %s", got, ownDevice)
	}
	if got := <-syncer.triggers; got.provider != contactDevice || got.chat != "" {
		t.Fatalf("❌ second request = %+v, want full pass for %s", got, contactDevice)
	}
}

func newTestHost(t *testing.T) host.Host {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	h, err := libp2p.New(
		libp2p.Identity(key),
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

func connectHosts(t *testing.T, from, to host.Host) {
	t.Helper()

	if err := from.Connect(context.Background(), peer.AddrInfo{ID: to.ID(), Addrs: to.Addrs()}); err != nil {
		t.Fatal("❌", err)
	}
}
