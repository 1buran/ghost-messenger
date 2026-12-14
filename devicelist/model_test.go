package devicelist_test

import (
	"crypto/rand"
	"iter"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/devicelist"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeDeviceListRoster struct {
	saved map[types.GhostID]bool
	pubs  map[types.GhostID][]byte
}

func (f fakeDeviceListRoster) Saved(id types.GhostID) bool { return f.saved[id] }

func (f fakeDeviceListRoster) AccountPub(id types.GhostID) ([]byte, bool, error) {
	pub, ok := f.pubs[id]
	return pub, ok, nil
}

func (fakeDeviceListRoster) All() iter.Seq[contacts.Contact] {
	return func(func(contacts.Contact) bool) {}
}

type fakeDeviceListStore struct {
	certs    map[types.PeerID]*protocol.GhostDeviceCert
	blocked  map[types.PeerID]bool
	versions map[types.GhostID]uint64
}

func (f *fakeDeviceListStore) SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error {
	f.certs[id] = cert
	return nil
}

func (f *fakeDeviceListStore) LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	cert, ok := f.certs[id]
	return cert, ok, nil
}

func (f *fakeDeviceListStore) SaveRuntime(string, []byte) error { return nil }

func (f *fakeDeviceListStore) LoadDevices(fn func(types.PeerID, *protocol.GhostDeviceCert) bool) error {
	for id, cert := range f.certs {
		if !fn(id, cert) {
			break
		}
	}
	return nil
}

func (f *fakeDeviceListStore) DeleteDevice(id types.PeerID) error {
	delete(f.certs, id)
	return nil
}

func (f *fakeDeviceListStore) BlockDevice(id types.PeerID) error {
	if f.blocked == nil {
		f.blocked = make(map[types.PeerID]bool)
	}
	f.blocked[id] = true
	return nil
}

func (f *fakeDeviceListStore) DeviceBlocked(id types.PeerID) (bool, error) {
	return f.blocked[id], nil
}

func (f *fakeDeviceListStore) DeviceListVersion(account types.GhostID) (uint64, error) {
	return f.versions[account], nil
}

func (f *fakeDeviceListStore) SaveDeviceListVersion(account types.GhostID, version uint64) error {
	if f.versions == nil {
		f.versions = make(map[types.GhostID]uint64)
	}
	f.versions[account] = version
	return nil
}

type fakeDeviceListAck struct {
	called bool
	msgID  string
	to     types.PeerID
}

func (f *fakeDeviceListAck) SendAck(msgID string, to types.PeerID, peer types.GhostID) error {
	f.called = true
	f.msgID = msgID
	f.to = to
	return nil
}

func TestModelStoresAndAcknowledges(t *testing.T) {
	t.Parallel()

	account, accountID, accountPub := deviceListAccount(t)
	list, err := devicelist.IssueDeviceList(account, []*protocol.GhostDeviceCert{
		deviceListCert(t, account, newDeviceListKey(t)),
		deviceListCert(t, account, newDeviceListKey(t)),
	}, 1)
	if err != nil {
		t.Fatal("❌", err)
	}
	payload, err := proto.Marshal(list)
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeDeviceListStore{certs: make(map[types.PeerID]*protocol.GhostDeviceCert)}
	ack := new(fakeDeviceListAck)
	model, err := devicelist.NewModel(
		fakeDeviceListRoster{
			saved: map[types.GhostID]bool{accountID: true},
			pubs:  map[types.GhostID][]byte{accountID: accountPub},
		},
		store,
		ack,
	)
	if err != nil {
		t.Fatal("❌", err)
	}

	effect := model.Update(deviceListIncoming(accountID, payload))
	if effect == nil {
		t.Fatal("❌ Update() returned nil")
	}
	effect()

	if len(store.certs) != 2 {
		t.Fatalf("❌ stored certs = %d, want 2", len(store.certs))
	}
	if !ack.called || ack.to != types.PeerID(peer.ID("device-1").String()) || ack.msgID != deviceListMessageID {
		t.Fatalf("❌ ack = %+v", ack)
	}
}

func TestModelRejectsTampering(t *testing.T) {
	t.Parallel()

	account, accountID, accountPub := deviceListAccount(t)
	list, err := devicelist.IssueDeviceList(account, []*protocol.GhostDeviceCert{
		deviceListCert(t, account, newDeviceListKey(t)),
	}, 1)
	if err != nil {
		t.Fatal("❌", err)
	}
	list.Version++
	payload, err := proto.Marshal(list)
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeDeviceListStore{certs: make(map[types.PeerID]*protocol.GhostDeviceCert)}
	ack := new(fakeDeviceListAck)
	model, err := devicelist.NewModel(
		fakeDeviceListRoster{
			saved: map[types.GhostID]bool{accountID: true},
			pubs:  map[types.GhostID][]byte{accountID: accountPub},
		},
		store,
		ack,
	)
	if err != nil {
		t.Fatal("❌", err)
	}

	model.Update(deviceListIncoming(accountID, payload))()
	if len(store.certs) != 0 || ack.called {
		t.Fatalf("❌ tampered list was applied: certs=%d ack=%v", len(store.certs), ack.called)
	}
}

func TestModelIgnoresUnknownContact(t *testing.T) {
	t.Parallel()

	account, accountID, _ := deviceListAccount(t)
	list, err := devicelist.IssueDeviceList(account, []*protocol.GhostDeviceCert{
		deviceListCert(t, account, newDeviceListKey(t)),
	}, 1)
	if err != nil {
		t.Fatal("❌", err)
	}
	payload, err := proto.Marshal(list)
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeDeviceListStore{certs: make(map[types.PeerID]*protocol.GhostDeviceCert)}
	ack := new(fakeDeviceListAck)
	model, err := devicelist.NewModel(
		fakeDeviceListRoster{
			saved: map[types.GhostID]bool{},
			pubs:  map[types.GhostID][]byte{accountID: mustDeviceListPub(t, account)},
		},
		store,
		ack,
	)
	if err != nil {
		t.Fatal("❌", err)
	}

	model.Update(deviceListIncoming(accountID, payload))()
	if len(store.certs) != 0 || ack.called {
		t.Fatalf("❌ unknown contact was applied: certs=%d ack=%v", len(store.certs), ack.called)
	}
}

type fakeMeetPending map[types.PeerID]bool

func (f fakeMeetPending) Pending(node types.PeerID) bool { return f[node] }

func TestModelAppliesDeviceListWhileMeetPending(t *testing.T) {
	t.Parallel()

	account, accountID, _ := deviceListAccount(t)
	list, err := devicelist.IssueDeviceList(account, []*protocol.GhostDeviceCert{
		deviceListCert(t, account, newDeviceListKey(t)),
	}, 1)
	if err != nil {
		t.Fatal("❌", err)
	}
	payload, err := proto.Marshal(list)
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeDeviceListStore{certs: make(map[types.PeerID]*protocol.GhostDeviceCert)}
	ack := new(fakeDeviceListAck)
	model, err := devicelist.NewModel(
		fakeDeviceListRoster{
			saved: map[types.GhostID]bool{},
			pubs:  map[types.GhostID][]byte{accountID: mustDeviceListPub(t, account)},
		},
		store,
		ack,
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	node := types.PeerID(peer.ID("device-1").String())
	model.SetMeetPending(fakeMeetPending{node: true})

	model.Update(deviceListIncoming(accountID, payload))()
	if len(store.certs) != 1 || !ack.called {
		t.Fatalf("❌ pending meet device list was not applied: certs=%d ack=%v", len(store.certs), ack.called)
	}
}

const deviceListMessageID = "123e4567-e89b-12d3-a456-426614174111"

func deviceListIncoming(from types.GhostID, payload []byte) *protocol.Incoming {
	return &protocol.Incoming{
		Peer: "device-1",
		Message: &protocol.GhostMessage{
			Type:      protocol.GhostMessage_DEVICE_LIST,
			Id:        deviceListMessageID,
			SenderId:  string(from),
			Timestamp: time.Now().Unix(),
			Blob:      payload,
		},
	}
}

func deviceListAccount(t *testing.T) (crypto.PrivKey, types.GhostID, []byte) {
	t.Helper()

	key := newDeviceListKey(t)
	id, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	pub, err := crypto.MarshalPublicKey(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	return key, id, pub
}

func newDeviceListKey(t *testing.T) crypto.PrivKey {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	return key
}

func deviceListCert(t *testing.T, account, device crypto.PrivKey) *protocol.GhostDeviceCert {
	t.Helper()

	cert, err := identity.IssueCert(account, device.GetPublic(), "device", false, time.Unix(1, 0))
	if err != nil {
		t.Fatal("❌", err)
	}
	return cert
}

func mustDeviceListPub(t *testing.T, key crypto.PrivKey) []byte {
	t.Helper()

	pub, err := crypto.MarshalPublicKey(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	return pub
}

func TestModelRemovesAndBlocksDeviceMissingFromList(t *testing.T) {
	t.Parallel()

	account, accountID, accountPub := deviceListAccount(t)
	keep := deviceListCert(t, account, newDeviceListKey(t))
	drop := deviceListCert(t, account, newDeviceListKey(t))
	keepEntry, err := identity.VerifyCert(keep)
	if err != nil {
		t.Fatal("❌", err)
	}
	dropEntry, err := identity.VerifyCert(drop)
	if err != nil {
		t.Fatal("❌", err)
	}

	list, err := devicelist.IssueDeviceList(account, []*protocol.GhostDeviceCert{keep}, 2)
	if err != nil {
		t.Fatal("❌", err)
	}
	payload, err := proto.Marshal(list)
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeDeviceListStore{
		certs: map[types.PeerID]*protocol.GhostDeviceCert{
			keepEntry.DeviceID: keep,
			dropEntry.DeviceID: drop,
		},
	}
	ack := new(fakeDeviceListAck)
	model, err := devicelist.NewModel(
		fakeDeviceListRoster{
			saved: map[types.GhostID]bool{accountID: true},
			pubs:  map[types.GhostID][]byte{accountID: accountPub},
		},
		store,
		ack,
	)
	if err != nil {
		t.Fatal("❌", err)
	}

	model.Update(deviceListIncoming(accountID, payload))()

	if _, ok := store.certs[dropEntry.DeviceID]; ok {
		t.Fatal("❌ revoked device certificate was not removed")
	}
	if !store.blocked[dropEntry.DeviceID] {
		t.Fatal("❌ revoked device was not blocked")
	}
	if store.versions[accountID] != 2 {
		t.Fatalf("❌ stored version = %d, want 2", store.versions[accountID])
	}
	if !ack.called {
		t.Fatal("❌ applied list was not acknowledged")
	}
}
