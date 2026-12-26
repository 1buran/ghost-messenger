package contactsync

import (
	"bytes"
	"context"
	"crypto/rand"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type certSyncEnv struct {
	master          *Syncer
	secondary       *Syncer
	masterPeer      types.PeerID
	secondaryStore  *testStore
	secondaryRoster *fakeRoster
	record          contacts.Record
	cert            *protocol.GhostDeviceCert
	deviceID        types.PeerID
}

func newCertSyncEnv(t *testing.T, contactOnSecondary bool) *certSyncEnv {
	t.Helper()

	masterKey, _ := newAccount(t)
	masterID, err := identity.DevicePeerID(masterKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	secondaryKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	secondaryID, err := identity.DevicePeerID(secondaryKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	contactKey, contactID := newAccount(t)
	contactDeviceKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	contactDeviceID, err := identity.DevicePeerID(contactDeviceKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	contactPub, err := crypto.MarshalPublicKey(contactKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	record := contacts.Record{
		ID:         contactID,
		Alias:      "Bot",
		Node:       contactDeviceID,
		AccountPub: contactPub,
		Bot:        true,
	}
	contactCert := newTestDeviceCert(t, contactKey, contactDeviceKey, "bot")
	masterCert := newTestDeviceCert(t, masterKey, masterKey, "master")
	secondaryCert := newTestDeviceCert(t, masterKey, secondaryKey, "secondary")
	masterStore := newTestStore(masterCert, secondaryCert, contactCert)
	secondaryStore := newTestStore(masterCert, secondaryCert)

	masterRoster := newFakeRoster(contacts.State{
		Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 10,
	})
	secondaryRoster := newFakeRoster()
	if contactOnSecondary {
		secondaryRoster.put(contacts.State{
			Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 10,
		})
	}

	masterHost := newTestHost(t, masterKey)
	secondaryHost := newTestHost(t, secondaryKey)
	masterSyncer := newTestSyncer(
		t, masterHost, masterID, masterKey, masterKey,
		masterStore, masterRoster, nil, nil,
	)
	secondarySyncer := newTestSyncer(
		t, secondaryHost, secondaryID, secondaryKey, nil,
		secondaryStore, secondaryRoster, nil, nil,
	)
	masterHost.SetStreamHandler(protocol.SyncCertsStreamID, masterSyncer.HandleCerts)
	secondaryHost.SetStreamHandler(protocol.SyncCertsStreamID, secondarySyncer.HandleCerts)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := secondaryHost.Connect(
		ctx, peer.AddrInfo{ID: masterHost.ID(), Addrs: masterHost.Addrs()},
	); err != nil {
		t.Fatal("❌", err)
	}
	return &certSyncEnv{
		master:          masterSyncer,
		secondary:       secondarySyncer,
		masterPeer:      masterID,
		secondaryStore:  secondaryStore,
		secondaryRoster: secondaryRoster,
		record:          record,
		cert:            contactCert,
		deviceID:        contactDeviceID,
	}
}

func TestCertDeltaSync(t *testing.T) {
	t.Parallel()

	env := newCertSyncEnv(t, true)
	var applied atomic.Int32
	env.secondary.SetCertsApplied(func() { applied.Add(1) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := env.secondary.requestCerts(ctx, env.masterPeer); err != nil {
		t.Fatal("❌", err)
	}
	waitForCondition(t, ctx, func() bool {
		_, ok, err := env.secondaryStore.LoadDevice(env.deviceID)
		return err == nil && ok
	}, "certificate was not synced")
	waitForCondition(t, ctx, func() bool {
		return applied.Load() > 0
	}, "certificate callback was not called")

	known, err := env.secondary.knownCertFingerprints()
	if err != nil {
		t.Fatal("❌", err)
	}
	want, err := identity.CertFingerprint(env.cert)
	if err != nil {
		t.Fatal("❌", err)
	}
	found := false
	for _, fingerprint := range known {
		if bytes.Equal(fingerprint, want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("❌ known fingerprints do not include the synced certificate")
	}
}

func TestCertWaitsForContact(t *testing.T) {
	t.Parallel()

	env := newCertSyncEnv(t, false)
	var applied atomic.Int32
	env.secondary.SetCertsApplied(func() { applied.Add(1) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := env.secondary.requestCerts(ctx, env.masterPeer); err != nil {
		t.Fatal("❌", err)
	}
	waitForCondition(t, ctx, func() bool {
		return hasWaitingCert(t, env.secondaryStore, env.record.ID, env.deviceID)
	}, "certificate was not saved as waiting")
	if _, ok, err := env.secondaryStore.LoadDevice(env.deviceID); err != nil || ok {
		t.Fatalf("❌ certificate became active before contact sync: ok=%v err=%v", ok, err)
	}
	if applied.Load() != 0 {
		t.Fatal("❌ certificate callback fired for a waiting certificate")
	}

	known, err := env.secondary.knownCertFingerprints()
	if err != nil {
		t.Fatal("❌", err)
	}
	want, err := identity.CertFingerprint(env.cert)
	if err != nil {
		t.Fatal("❌", err)
	}
	found := false
	for _, fingerprint := range known {
		if bytes.Equal(fingerprint, want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("❌ waiting certificate fingerprint is missing from known certs")
	}

	env.secondaryRoster.put(contacts.State{
		Record: env.record, Operation: contacts.OperationUpdate, UpdatedAt: 10,
	})
	env.secondary.promoteWaitingCerts()
	if _, ok, err := env.secondaryStore.LoadDevice(env.deviceID); err != nil || !ok {
		t.Fatalf("❌ promoted certificate = (ok=%v, err=%v), want stored", ok, err)
	}
	if hasWaitingCert(t, env.secondaryStore, env.record.ID, env.deviceID) {
		t.Fatal("❌ waiting certificate was not removed after promotion")
	}
	if applied.Load() != 1 {
		t.Fatalf("❌ certificate callback count = %d, want 1", applied.Load())
	}
}

func TestApplyCertSkipsBlockedDevice(t *testing.T) {
	t.Parallel()

	contactKey, contactID := newAccount(t)
	deviceKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	deviceID, err := identity.DevicePeerID(deviceKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	accountPub, err := crypto.MarshalPublicKey(contactKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	cert := newTestDeviceCert(t, contactKey, deviceKey, "revoked")
	record := contacts.Record{ID: contactID, Node: deviceID, AccountPub: accountPub}
	states := []contacts.State{{
		Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 10,
	}}

	localKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	localID, err := identity.DevicePeerID(localKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	store := newTestStore()
	store.blocked[deviceID] = true
	syncer := newTestSyncer(
		t, newTestHost(t, localKey), localID, localKey, nil,
		store, newFakeRoster(), nil, nil,
	)
	changed, err := syncer.applyCert(states, cert)
	if err != nil {
		t.Fatal("❌", err)
	}
	if changed {
		t.Fatal("❌ blocked certificate was applied")
	}
	if _, ok, err := store.LoadDevice(deviceID); err != nil || ok {
		t.Fatalf("❌ blocked certificate = (ok=%v, err=%v), want absent", ok, err)
	}
	if hasWaitingCert(t, store, contactID, deviceID) {
		t.Fatal("❌ blocked certificate was saved as waiting")
	}
}

func waitForCondition(t *testing.T, ctx context.Context, ready func() bool, message string) {
	t.Helper()
	for {
		if ready() {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("❌", message)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func hasWaitingCert(t *testing.T, store *testStore, account types.GhostID, device types.PeerID) bool {
	t.Helper()
	found := false
	if err := store.ListWaitingCerts(
		func(gotAccount types.GhostID, gotDevice types.PeerID, _ *protocol.GhostDeviceCert) bool {
			if gotAccount == account && gotDevice == device {
				found = true
				return false
			}
			return true
		},
	); err != nil {
		t.Fatal("❌", err)
	}
	return found
}
