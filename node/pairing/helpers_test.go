package pairing_test

import (
	"crypto/rand"
	"sync"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/pairing"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeStore struct {
	mu    sync.Mutex
	certs map[types.PeerID]*protocol.GhostDeviceCert
}

func newFakeStore() *fakeStore {
	return &fakeStore{certs: make(map[types.PeerID]*protocol.GhostDeviceCert)}
}

func (f *fakeStore) SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.certs[id] = cert
	return nil
}

func (f *fakeStore) cert(id types.PeerID) (*protocol.GhostDeviceCert, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cert, ok := f.certs[id]
	return cert, ok
}

func (f *fakeStore) ids() []types.PeerID {
	f.mu.Lock()
	defer f.mu.Unlock()
	ids := make([]types.PeerID, 0, len(f.certs))
	for id := range f.certs {
		ids = append(ids, id)
	}
	return ids
}

func (f *fakeStore) waitCert(t *testing.T, id types.PeerID) *protocol.GhostDeviceCert {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for {
		if cert, ok := f.cert(id); ok {
			return cert
		}
		if time.Now().After(deadline) {
			t.Fatalf("❌ pairing certificate was not stored for %s, have %v", id, f.ids())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fakeStore) waitNoCert(t *testing.T, id types.PeerID) {
	t.Helper()

	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		if _, ok := f.cert(id); ok {
			t.Fatal("❌ an unexpected pairing certificate was stored")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

type fakeNotifier struct {
	succeeded chan types.PeerID
	failed    chan types.PeerID
	devices   chan struct{}
}

func newFakeNotifier() *fakeNotifier {
	return &fakeNotifier{
		succeeded: make(chan types.PeerID, 1),
		failed:    make(chan types.PeerID, 1),
		devices:   make(chan struct{}, 1),
	}
}

func (f *fakeNotifier) PairingSucceeded(peer types.PeerID) {
	select {
	case f.succeeded <- peer:
	default:
	}
}

func (f *fakeNotifier) PairingFailed(peer types.PeerID) {
	select {
	case f.failed <- peer:
	default:
	}
}

func (f *fakeNotifier) Devices() {
	select {
	case f.devices <- struct{}{}:
	default:
	}
}

type fakeAnnouncer struct {
	called chan struct{}
}

func newFakeAnnouncer() *fakeAnnouncer {
	return &fakeAnnouncer{called: make(chan struct{}, 1)}
}

func (f *fakeAnnouncer) Broadcast() error {
	select {
	case f.called <- struct{}{}:
	default:
	}
	return nil
}

type fakeContactsSyncer struct {
	mu     sync.Mutex
	called chan types.PeerID
	status chan struct{}
	err    error
}

func newFakeContactsSyncer() *fakeContactsSyncer {
	return &fakeContactsSyncer{
		called: make(chan types.PeerID, 1),
		status: make(chan struct{}, 1),
	}
}

func (f *fakeContactsSyncer) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *fakeContactsSyncer) PullContacts(peer types.PeerID) error {
	f.mu.Lock()
	err := f.err
	f.mu.Unlock()
	select {
	case f.called <- peer:
	default:
	}
	return err
}

func (f *fakeContactsSyncer) NotifyStatus() {
	select {
	case f.status <- struct{}{}:
	default:
	}
}

func waitNotification(t *testing.T, ch <-chan types.PeerID) types.PeerID {
	t.Helper()

	select {
	case peer := <-ch:
		return peer
	case <-time.After(3 * time.Second):
		t.Fatal("❌ pairing notification was not delivered")
		return ""
	}
}

type pairFixture struct {
	master          *pairing.Service
	joiner          *pairing.Service
	masterHost      host.Host
	joinerHost      host.Host
	accountID       types.GhostID
	masterStore     *fakeStore
	joinerStore     *fakeStore
	masterNotifier  *fakeNotifier
	joinerNotifier  *fakeNotifier
	masterAnnouncer *fakeAnnouncer
	joinerContacts  *fakeContactsSyncer
}

func newPairFixture(t *testing.T) pairFixture {
	t.Helper()

	masterKey := newTestKey(t)
	joinerKey := newTestKey(t)
	masterHost := newTestHost(t, masterKey)
	joinerHost := newTestHost(t, joinerKey)

	accountID, err := identity.AccountID(masterKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}

	masterStore := newFakeStore()
	masterNotifier := newFakeNotifier()
	masterAnnouncer := newFakeAnnouncer()
	master, err := pairing.NewService(
		masterHost, accountID, masterKey, masterStore, masterNotifier, masterAnnouncer, nil, false,
	)
	if err != nil {
		t.Fatal("❌", err)
	}

	joinerStore := newFakeStore()
	joinerNotifier := newFakeNotifier()
	joinerContacts := newFakeContactsSyncer()
	joiner, err := pairing.NewService(
		joinerHost, "", nil, joinerStore, joinerNotifier, nil, joinerContacts, true,
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	masterHost.SetStreamHandler(protocol.PairDevicesStreamID, master.Handle)
	joinerHost.SetStreamHandler(protocol.PairDevicesStreamID, joiner.Handle)

	return pairFixture{
		master:          master,
		joiner:          joiner,
		masterHost:      masterHost,
		joinerHost:      joinerHost,
		accountID:       accountID,
		masterStore:     masterStore,
		joinerStore:     joinerStore,
		masterNotifier:  masterNotifier,
		joinerNotifier:  joinerNotifier,
		masterAnnouncer: masterAnnouncer,
		joinerContacts:  joinerContacts,
	}
}

func newTestKey(t *testing.T) crypto.PrivKey {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	return key
}

func newTestHost(t *testing.T, key crypto.PrivKey) host.Host {
	t.Helper()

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

func mustParseToken(t *testing.T, raw string) pairing.Token {
	t.Helper()

	token, err := pairing.ParseToken(raw)
	if err != nil {
		t.Fatal("❌", err)
	}
	return token
}
