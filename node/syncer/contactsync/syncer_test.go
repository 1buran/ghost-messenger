package contactsync

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/syncer/state"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestSnapshotBootstrap(t *testing.T) {
	t.Parallel()

	masterKey, accountID := newAccount(t)
	secondaryKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	secondaryID, err := identity.DevicePeerID(secondaryKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	masterID, err := identity.DevicePeerID(masterKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}

	masterHost := newTestHost(t, masterKey)
	secondaryHost := newTestHost(t, secondaryKey)
	otherKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	otherID, err := identity.DevicePeerID(otherKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	masterCert := newTestDeviceCert(t, masterKey, masterKey, "master")
	secondaryCert := newTestDeviceCert(t, masterKey, secondaryKey, "secondary")
	otherCert := newTestDeviceCert(t, masterKey, otherKey, "other")
	masterStore := newTestStore(masterCert, secondaryCert, otherCert)
	secondaryStore := newTestStore(masterCert, secondaryCert)

	record := newContactRecord(t)
	masterRoster := newFakeRoster(contacts.State{
		Record:    record,
		Operation: contacts.OperationUpdate,
		UpdatedAt: 10,
	})
	secondaryRoster := newFakeRoster()
	notifier := newFakeNotifier()

	masterSyncer := newTestSyncer(
		t, masterHost, masterID, masterKey, masterKey,
		masterStore, masterRoster, notifier, nil,
	)
	secondarySyncer := newTestSyncer(
		t, secondaryHost, secondaryID, secondaryKey, nil,
		secondaryStore, secondaryRoster, notifier, nil,
	)
	masterHost.SetStreamHandler(protocol.SyncContactsStreamID, masterSyncer.Handle)
	masterHost.SetStreamHandler(protocol.PairContactsStreamID, masterSyncer.HandlePairContacts)
	masterHost.SetStreamHandler(protocol.SyncNodesStreamID, masterSyncer.HandleNodes)
	secondaryHost.SetStreamHandler(protocol.SyncContactsStreamID, secondarySyncer.Handle)
	secondaryHost.SetStreamHandler(protocol.PairContactsStreamID, secondarySyncer.HandlePairContacts)
	secondaryHost.SetStreamHandler(protocol.SyncNodesStreamID, secondarySyncer.HandleNodes)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := secondaryHost.Connect(ctx, peer.AddrInfo{ID: masterHost.ID(), Addrs: masterHost.Addrs()}); err != nil {
		t.Fatal("❌", err)
	}
	if err := secondarySyncer.RequestContacts(ctx); err != nil {
		t.Fatal("❌", err)
	}
	select {
	case synced := <-notifier.status:
		if !synced {
			t.Fatal("❌ contact status reported pending after snapshot")
		}
	case <-ctx.Done():
		t.Fatal("❌ snapshot was not applied")
	}

	got, ok := secondaryRoster.get(record.ID)
	if !ok {
		t.Fatal("❌ snapshot did not store the contact")
	}
	if got.Record.Alias != record.Alias || got.Record.Node != record.Node {
		t.Fatalf("❌ snapshot contact = %+v, want %+v", got.Record, record)
	}
	if got.UpdatedAt != 10 {
		t.Fatalf("❌ snapshot timestamp = %d, want 10", got.UpdatedAt)
	}
	if _, ok, err := secondaryStore.LoadRuntime(markerKey(accountID)); err != nil || !ok {
		t.Fatalf("❌ snapshot marker = (%v, %v), want true", ok, err)
	}
	if _, ok, err := secondaryStore.LoadDevice(otherID); err != nil || !ok {
		t.Fatalf("❌ snapshot did not cache the other node certificate: ok=%v err=%v", ok, err)
	}

	if err := masterSyncer.RefreshNodes(); err != nil {
		t.Fatal("❌", err)
	}
	nodesVersion := waitForNodes(t, secondaryStore, ctx, 3)

	if err := masterSyncer.RemoveNode(otherID); err != nil {
		t.Fatal("❌", err)
	}
	waitForNodesVersion(t, secondaryStore, ctx, nodesVersion, 2)
	if _, ok, err := secondaryStore.LoadDevice(otherID); err != nil || ok {
		t.Fatalf("❌ removed node certificate still cached: ok=%v err=%v", ok, err)
	}
}

func waitForNodes(t *testing.T, store *testStore, ctx context.Context, count int) uint64 {
	t.Helper()
	for {
		version, nodes, err := store.LoadNodes()
		if err == nil && version != 0 && len(nodes) == count {
			return version
		}
		select {
		case <-ctx.Done():
			t.Fatalf("❌ secondary did not receive the nodes: version=%d nodes=%d err=%v", version, len(nodes), err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func waitForNodesVersion(t *testing.T, store *testStore, ctx context.Context, after uint64, count int) {
	t.Helper()
	for {
		version, nodes, err := store.LoadNodes()
		if err == nil && version > after && len(nodes) == count {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("❌ secondary did not receive the updated nodes: version=%d nodes=%d err=%v", version, len(nodes), err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestGossipMergesNewerContactAndDeletion(t *testing.T) {
	t.Parallel()

	masterKey, accountID := newAccount(t)
	secondaryKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	secondaryID, err := identity.DevicePeerID(secondaryKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	masterID, err := identity.DevicePeerID(masterKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}

	masterHost := newTestHost(t, masterKey)
	secondaryHost := newTestHost(t, secondaryKey)
	otherKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	otherID, err := identity.DevicePeerID(otherKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	masterCert := newTestDeviceCert(t, masterKey, masterKey, "master")
	secondaryCert := newTestDeviceCert(t, masterKey, secondaryKey, "secondary")
	otherCert := newTestDeviceCert(t, masterKey, otherKey, "other")
	masterStore := newTestStore(masterCert, secondaryCert, otherCert)
	secondaryStore := newTestStore(masterCert, secondaryCert)
	if err := secondaryStore.SaveRuntime(markerKey(accountID), []byte{1}); err != nil {
		t.Fatal("❌", err)
	}

	_ = otherID
	record := newContactRecord(t)
	record.Alias = "Old"
	masterRoster := newFakeRoster(contacts.State{
		Record:    record,
		Operation: contacts.OperationUpdate,
		UpdatedAt: 10,
	})
	secondaryRoster := newFakeRoster()

	masterSyncer := newTestSyncer(
		t, masterHost, masterID, masterKey, masterKey,
		masterStore, masterRoster, nil, nil,
	)
	secondarySyncer := newTestSyncer(
		t, secondaryHost, secondaryID, secondaryKey, nil,
		secondaryStore, secondaryRoster, nil, nil,
	)
	masterHost.SetStreamHandler(protocol.SyncContactsStreamID, masterSyncer.Handle)
	masterHost.SetStreamHandler(protocol.PairContactsStreamID, masterSyncer.HandlePairContacts)
	masterHost.SetStreamHandler(protocol.SyncNodesStreamID, masterSyncer.HandleNodes)
	secondaryHost.SetStreamHandler(protocol.SyncContactsStreamID, secondarySyncer.Handle)
	secondaryHost.SetStreamHandler(protocol.PairContactsStreamID, secondarySyncer.HandlePairContacts)
	secondaryHost.SetStreamHandler(protocol.SyncNodesStreamID, secondarySyncer.HandleNodes)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := secondaryHost.Connect(ctx, peer.AddrInfo{ID: masterHost.ID(), Addrs: masterHost.Addrs()}); err != nil {
		t.Fatal("❌", err)
	}

	masterLocal, err := masterSyncer.localEntry()
	if err != nil {
		t.Fatal("❌", err)
	}
	masterSyncer.gossipContactChangesTo(ctx, masterLocal.AccountID, secondaryID)
	waitForState(t, secondaryRoster, record.ID, false, ctx)

	newer := record
	newer.Alias = "New"
	old := masterRoster.put(contacts.State{
		Record:    record,
		Operation: contacts.OperationUpdate,
		UpdatedAt: 10,
	})
	if old.UpdatedAt != 10 {
		t.Fatalf("❌ master timestamp = %d, want 10", old.UpdatedAt)
	}
	secondaryRoster.put(contacts.State{
		Record:    newer,
		Operation: contacts.OperationUpdate,
		UpdatedAt: 20,
	})
	// Replay the stale master state. The secondary must return its newer state
	// instead of silently acknowledging the old one.
	if err := masterSyncer.sendPush(ctx, secondaryID, []*protocol.GhostContact{contactToProto(old)}); err != nil {
		t.Fatal("❌", err)
	}
	waitForAlias(t, masterRoster, record.ID, "New", ctx)

	secondaryRoster.put(contacts.State{
		Record:    newer,
		Operation: contacts.OperationDelete,
		UpdatedAt: 30,
	})
	secondaryLocal, err := secondarySyncer.localEntry()
	if err != nil {
		t.Fatal("❌", err)
	}
	secondarySyncer.gossipContactChangesTo(ctx, secondaryLocal.AccountID, masterID)
	waitForState(t, masterRoster, record.ID, true, ctx)
	if got, _ := masterRoster.get(record.ID); got.UpdatedAt != 30 {
		t.Fatalf("❌ deletion timestamp = %d, want 30", got.UpdatedAt)
	}

}

func TestSnapshotCarriesContactDeviceCertificates(t *testing.T) {
	t.Parallel()

	masterKey, masterID := newAccount(t)
	contactKey, contactID := newAccount(t)
	contactDeviceKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	contactDeviceID, err := identity.DevicePeerID(contactDeviceKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	accountPub, err := crypto.MarshalPublicKey(contactKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	record := contacts.Record{
		ID: contactID, Alias: "Bob", Node: contactDeviceID, AccountPub: accountPub,
	}
	cert := newTestDeviceCert(t, contactKey, contactDeviceKey, "contact")
	snapshot, err := IssueSnapshot(
		masterKey, masterID, "Uriel",
		[]contacts.State{{Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 10}},
		nil, []*protocol.GhostDeviceCert{cert},
	)
	if err != nil {
		t.Fatalf("❌ IssueSnapshot() error = %v", err)
	}
	if err := VerifySnapshot(snapshot, masterKey.GetPublic()); err != nil {
		t.Fatalf("❌ VerifySnapshot() error = %v", err)
	}

	secondaryKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	secondaryID, err := identity.DevicePeerID(secondaryKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	store := newTestStore()
	syncer := newTestSyncer(
		t, newTestHost(t, secondaryKey), secondaryID, secondaryKey, nil,
		store, newFakeRoster(), newFakeNotifier(), nil,
	)
	if err := syncer.applySnapshot(masterID, snapshot); err != nil {
		t.Fatalf("❌ applySnapshot() error = %v", err)
	}
	if _, ok, err := store.LoadDevice(contactDeviceID); err != nil || !ok {
		t.Fatalf("❌ contact device certificate = (ok=%v, err=%v), want stored", ok, err)
	}
}

func TestSnapshotRejectsTampering(t *testing.T) {
	t.Parallel()

	accountKey, accountID := newAccount(t)
	record := newContactRecord(t)
	state := contacts.State{Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 5}
	snapshot, err := IssueSnapshot(accountKey, accountID, "Uriel", []contacts.State{state}, nil, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := VerifySnapshot(snapshot, accountKey.GetPublic()); err != nil {
		t.Fatal("❌", err)
	}
	snapshot.Contacts[0].Alias = "Mallory"
	if err := VerifySnapshot(snapshot, accountKey.GetPublic()); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("❌ VerifySnapshot() error = %v, want %v", err, ErrInvalidSnapshot)
	}
}

func TestLocalStateTimestampWins(t *testing.T) {
	t.Parallel()

	old := contacts.State{UpdatedAt: 1}
	newer := contacts.State{UpdatedAt: 2}
	if !newer.After(old) {
		t.Fatal("❌ a newer state does not win")
	}
	if old.After(newer) {
		t.Fatal("❌ an older state won")
	}
	if old.After(old) {
		t.Fatal("❌ equal timestamps must not replace state")
	}
}

type fakeRoster struct {
	mu     sync.Mutex
	states map[types.GhostID]contacts.State
}

func newFakeRoster(initial ...contacts.State) *fakeRoster {
	r := &fakeRoster{states: make(map[types.GhostID]contacts.State)}
	for _, state := range initial {
		r.states[state.Record.ID] = state
	}
	return r
}

func (r *fakeRoster) States() ([]contacts.State, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]contacts.State, 0, len(r.states))
	for _, state := range r.states {
		out = append(out, state)
	}
	return out, nil
}

func (r *fakeRoster) Alias(id types.GhostID) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.states[id].Record.Alias
}

func (r *fakeRoster) SetAlias(id types.GhostID, alias string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.states[id]
	state.Record.ID = id
	state.Record.Alias = alias
	r.states[id] = state
}

func (r *fakeRoster) MergeState(in contacts.State) (contacts.State, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.states[in.Record.ID]
	if ok && !in.After(cur) {
		return cur, false, nil
	}
	r.states[in.Record.ID] = in
	return in, true, nil
}

func (r *fakeRoster) put(state contacts.State) contacts.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states[state.Record.ID] = state
	return state
}

func (r *fakeRoster) get(id types.GhostID) (contacts.State, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.states[id]
	return state, ok
}

func waitForAlias(t *testing.T, roster *fakeRoster, id types.GhostID, alias string, ctx context.Context) {
	t.Helper()
	for {
		if state, ok := roster.get(id); ok && !state.Deleted() && state.Record.Alias == alias {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("❌ contact %s did not reach alias %q", id, alias)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func waitForState(t *testing.T, roster *fakeRoster, id types.GhostID, deleted bool, ctx context.Context) {
	t.Helper()
	for {
		if state, ok := roster.get(id); ok && state.Deleted() == deleted {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("❌ contact %s did not reach deleted=%v", id, deleted)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

type fakeNotifier struct {
	status chan bool
}

func newFakeNotifier() *fakeNotifier {
	return &fakeNotifier{status: make(chan bool, 1)}
}

func (f *fakeNotifier) ContactsStatus(synced bool) {
	select {
	case f.status <- synced:
	default:
	}
}

func (f *fakeNotifier) ContactsMerged() {}

func (f *fakeNotifier) Devices() {}

type testStore struct {
	mu           sync.Mutex
	certs        map[types.PeerID]*protocol.GhostDeviceCert
	waiting      map[types.GhostID]map[types.PeerID]*protocol.GhostDeviceCert
	blocked      map[types.PeerID]bool
	runtime      map[string][]byte
	nodesVersion uint64
	nodes        []*protocol.GhostNode
}

func newTestStore(certs ...*protocol.GhostDeviceCert) *testStore {
	store := &testStore{
		certs:   make(map[types.PeerID]*protocol.GhostDeviceCert),
		waiting: make(map[types.GhostID]map[types.PeerID]*protocol.GhostDeviceCert),
		blocked: make(map[types.PeerID]bool),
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

func (s *testStore) LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cert, ok := s.certs[id]
	return cert, ok, nil
}

func (s *testStore) SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.certs[id] = cert
	return nil
}

func (s *testStore) DeleteDevice(id types.PeerID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.certs, id)
	return nil
}

func (s *testStore) DeviceBlocked(id types.PeerID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.blocked[id], nil
}

func (s *testStore) LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, cert := range s.certs {
		if !fn(id, cert) {
			break
		}
	}
	return nil
}

func (s *testStore) SaveWaitingCert(
	account types.GhostID,
	id types.PeerID,
	cert *protocol.GhostDeviceCert,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waiting[account] == nil {
		s.waiting[account] = make(map[types.PeerID]*protocol.GhostDeviceCert)
	}
	s.waiting[account][id] = cert
	return nil
}

func (s *testStore) DeleteWaitingCert(account types.GhostID, id types.PeerID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.waiting[account], id)
	return nil
}

func (s *testStore) ListWaitingCerts(
	fn func(account types.GhostID, id types.PeerID, cert *protocol.GhostDeviceCert) bool,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for account, certs := range s.waiting {
		for id, cert := range certs {
			if !fn(account, id, cert) {
				return nil
			}
		}
	}
	return nil
}

func (s *testStore) LoadRuntime(key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.runtime[key]
	return append([]byte(nil), value...), ok, nil
}

func (s *testStore) SaveRuntime(key string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runtime[key] = append([]byte(nil), value...)
	return nil
}

func (s *testStore) UpdateRuntime(
	key string,
	fn func(old []byte, found bool) (next []byte, write bool, err error),
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, found := s.runtime[key]
	next, write, err := fn(append([]byte(nil), value...), found)
	if err != nil || !write {
		return err
	}
	s.runtime[key] = append([]byte(nil), next...)
	return nil
}

func (s *testStore) DeleteRuntime(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runtime, key)
	return nil
}

func (s *testStore) LoadNodes() (uint64, []*protocol.GhostNode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nodesVersion, append([]*protocol.GhostNode(nil), s.nodes...), nil
}

func (s *testStore) SaveNodes(version uint64, nodes []*protocol.GhostNode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodesVersion = version
	s.nodes = append([]*protocol.GhostNode(nil), nodes...)
	return nil
}

func (s *testStore) UpdateNodes(
	fn func(version uint64, nodes []*protocol.GhostNode) (
		nextVersion uint64,
		nextNodes []*protocol.GhostNode,
		write bool,
		err error,
	),
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	nextVersion, nextNodes, write, err := fn(
		s.nodesVersion,
		append([]*protocol.GhostNode(nil), s.nodes...),
	)
	if err != nil || !write {
		return err
	}
	s.nodesVersion = nextVersion
	s.nodes = append([]*protocol.GhostNode(nil), nextNodes...)
	return nil
}

func (s *testStore) NodesVersion() (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nodesVersion, nil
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

func newAccount(t *testing.T) (crypto.PrivKey, types.GhostID) {
	t.Helper()
	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	id, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	return key, id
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

func newTestSyncer(
	t *testing.T,
	h host.Host,
	local types.PeerID,
	deviceKey crypto.PrivKey,
	accountKey crypto.PrivKey,
	store *testStore,
	roster Roster,
	notify Notifier,
	connect Connector,
) *Syncer {
	t.Helper()
	s, err := New(
		h, local, deviceKey, accountKey,
		state.NewDevices(store), state.NewNodes(store), state.NewContactAcks(store), store,
		roster, notify, connect,
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	return s
}

func newContactRecord(t *testing.T) contacts.Record {
	t.Helper()
	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	id, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	node, err := identity.DevicePeerID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	pub, err := crypto.MarshalPublicKey(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	return contacts.Record{ID: id, Alias: "Bob", Node: node, AccountPub: pub, Tags: []string{"work"}}
}

func TestContactSpecRoundTrip(t *testing.T) {
	t.Parallel()

	record := newContactRecord(t)
	record.Bot = true

	spec, err := protocol.MarshalBotManifest(&protocol.GhostBotManifest{
		Commands: []*protocol.GhostBotManifest_Command{
			{Name: "/start", Type: protocol.GhostBot_START},
		},
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	record.Spec = spec

	state := contacts.State{
		Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 10,
	}
	if err := ValidateState(state); err != nil {
		t.Fatalf("❌ ValidateState() error = %v", err)
	}
	got, err := contactStateFromProto(contactToProto(state))
	if err != nil {
		t.Fatalf("❌ contactStateFromProto() error = %v", err)
	}
	if !slices.Equal(got.Record.Spec, record.Spec) {
		t.Fatalf("❌ spec = %q, want %q", got.Record.Spec, record.Spec)
	}
	got.Record.Spec = []byte("bm90IGEgc3BlYw==")
	if err := ValidateState(got); err == nil {
		t.Fatal("❌ ValidateState accepted an invalid bot spec")
	}
}
