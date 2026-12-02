package syncer

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestRequestContactsAppliesSnapshot(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	masterKey := accountKey
	joinerKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	masterHost := newTestHost(t, masterKey)
	joinerHost := newTestHost(t, joinerKey)

	masterID, err := identity.DevicePeerID(masterKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	joinerID, err := identity.DevicePeerID(joinerKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	masterCert := newTestDeviceCert(t, masterKey, masterKey, "master")
	joinerCert := newTestDeviceCert(t, masterKey, joinerKey, "joiner")

	masterStore := newTestSyncStore(masterCert, joinerCert)
	joinerStore := newTestSyncStore(joinerCert)
	record := newContactRecord(t, "Bob", []string{"work"})
	masterContacts := &fakeContacts{snapshot: []contacts.Record{record}}
	joinerContacts := new(fakeContacts)
	notifier := newFakeSyncNotifier()

	master, err := NewContactsSyncer(masterHost, masterID, masterKey, masterStore, masterContacts, nil, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	joiner, err := NewContactsSyncer(joinerHost, joinerID, joinerKey, joinerStore, joinerContacts, notifier, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	masterHost.SetStreamHandler(protocol.SyncContactsStreamID, master.Handle)
	joinerHost.SetStreamHandler(protocol.SyncContactsStreamID, joiner.Handle)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := joinerHost.Connect(ctx, peer.AddrInfo{ID: masterHost.ID(), Addrs: masterHost.Addrs()}); err != nil {
		t.Fatal("❌", err)
	}

	if err := joiner.RequestContacts(ctx); err != nil {
		t.Fatal("❌", err)
	}
	select {
	case synced := <-notifier.status:
		if !synced {
			t.Fatal("❌ contact status reported pending after apply")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("❌ contact status was not published after apply")
	}
	joinerContacts.mu.Lock()
	applied := joinerContacts.applied
	appliedCount := joinerContacts.appliedCount
	joinerContacts.mu.Unlock()
	if appliedCount != 1 || len(applied) != 1 {
		t.Fatalf("❌ applied = %d records, count %d, want 1", len(applied), appliedCount)
	}
	if applied[0].ID != record.ID || applied[0].Alias != record.Alias {
		t.Fatalf("❌ applied record = %+v, want %+v", applied[0], record)
	}

	version, ok, err := joinerStore.LoadRuntime(contactsVersionKey(accountID))
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || len(version) != 8 {
		t.Fatalf("❌ snapshot version was not stored: ok=%v value=%x", ok, version)
	}
}

func TestHandlePullContactsRejectsUnknownDevice(t *testing.T) {
	t.Parallel()

	accountKey, _ := newAccount(t)
	masterKey := accountKey
	joinerKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	masterHost := newTestHost(t, masterKey)
	masterID, err := identity.DevicePeerID(masterKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	joinerID, err := identity.DevicePeerID(joinerKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}

	// The master does not know the joining device certificate.
	masterStore := newTestSyncStore(newTestDeviceCert(t, masterKey, masterKey, "master"))
	master, err := NewContactsSyncer(masterHost, masterID, masterKey, masterStore, &fakeContacts{}, nil, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := master.handlePullContacts(joinerID); !errors.Is(err, ErrContactsUnauthorized) {
		t.Fatalf("❌ handlePullContacts() error = %v, want %v", err, ErrContactsUnauthorized)
	}
}

type fakeSyncNotifier struct {
	status chan bool
}

func newFakeSyncNotifier() *fakeSyncNotifier {
	return &fakeSyncNotifier{status: make(chan bool, 1)}
}

func (f *fakeSyncNotifier) ContactsStatus(synced bool) {
	select {
	case f.status <- synced:
	default:
	}
}

type fakeContacts struct {
	mu           sync.Mutex
	snapshot     []contacts.Record
	applied      []contacts.Record
	appliedCount int
}

func (f *fakeContacts) Snapshot() ([]contacts.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]contacts.Record(nil), f.snapshot...), nil
}

func (f *fakeContacts) ApplySnapshot(records []contacts.Record) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applied = append([]contacts.Record(nil), records...)
	f.appliedCount++
	return nil
}

type testSyncStore struct {
	mu      sync.Mutex
	certs   map[types.PeerID]*protocol.GhostDeviceCert
	runtime map[string][]byte
}

func newTestSyncStore(certs ...*protocol.GhostDeviceCert) *testSyncStore {
	store := &testSyncStore{
		certs:   make(map[types.PeerID]*protocol.GhostDeviceCert),
		runtime: make(map[string][]byte),
	}
	for _, cert := range certs {
		entry, err := identity.VerifyCert(cert)
		if err != nil {
			panic(err)
		}
		store.certs[entry.DeviceID] = cert
	}
	return store
}

func (s *testSyncStore) LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cert, ok := s.certs[id]
	return cert, ok, nil
}

func (s *testSyncStore) LoadRuntime(key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.runtime[key]
	return append([]byte(nil), value...), ok, nil
}

func (s *testSyncStore) SaveRuntime(key string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runtime[key] = append([]byte(nil), value...)
	return nil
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

func newTestDeviceCert(
	t *testing.T,
	accountKey crypto.PrivKey,
	deviceKey crypto.PrivKey,
	name string,
) *protocol.GhostDeviceCert {
	t.Helper()
	cert, err := identity.IssueCert(accountKey, deviceKey.GetPublic(), name, false, time.Now())
	if err != nil {
		t.Fatal("❌", err)
	}
	return cert
}

func TestPullContactsRejectsTamperedSnapshot(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	record := newContactRecord(t, "Bob", nil)
	snapshot, err := IssueContactsSnapshot(accountKey, accountID, []contacts.Record{record}, 1)
	if err != nil {
		t.Fatal("❌", err)
	}
	snapshot.Contacts[0].Alias = "Mallory"
	if _, err := VerifyContactsSnapshot(snapshot, accountKey.GetPublic()); !errors.Is(err, ErrContactsSnapshot) {
		t.Fatalf("❌ VerifyContactsSnapshot() error = %v, want %v", err, ErrContactsSnapshot)
	}
}

func TestSyncedTracksRuntimeMarker(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	joinerKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	joinerHost := newTestHost(t, joinerKey)
	joinerID, err := identity.DevicePeerID(joinerKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	store := newTestSyncStore(newTestDeviceCert(t, accountKey, joinerKey, "joiner"))
	svc, err := NewContactsSyncer(joinerHost, joinerID, nil, store, &fakeContacts{}, nil, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	if svc.Synced() {
		t.Fatal("❌ a pending device reports synced")
	}
	if svc.RestartRequired() {
		t.Fatal("❌ a pending device requires a restart")
	}

	version := make([]byte, 8)
	if err := store.SaveRuntime(contactsVersionKey(accountID), version); err != nil {
		t.Fatal("❌", err)
	}
	if !svc.Synced() {
		t.Fatal("❌ a device with a stored snapshot version is not synced")
	}
	if !svc.RestartRequired() {
		t.Fatal("❌ a synced secondary does not require a restart")
	}
}

func TestMasterNeverRestartsAfterSync(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	masterHost := newTestHost(t, accountKey)
	masterID, err := identity.DevicePeerID(accountKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	store := newTestSyncStore(newTestDeviceCert(t, accountKey, accountKey, "master"))
	svc, err := NewContactsSyncer(masterHost, masterID, accountKey, store, &fakeContacts{}, nil, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	version := make([]byte, 8)
	if err := store.SaveRuntime(contactsVersionKey(accountID), version); err != nil {
		t.Fatal("❌", err)
	}
	if !svc.Synced() {
		t.Fatal("❌ the master is not synced")
	}
	if svc.RestartRequired() {
		t.Fatal("❌ the master requires a restart")
	}
}
