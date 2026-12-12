package devicelist_test

import (
	"crypto/rand"
	"iter"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/devicelist"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeStore struct {
	certs    []*protocol.GhostDeviceCert
	deleted  map[types.PeerID]bool
	blocked  map[types.PeerID]bool
	versions map[types.GhostID]uint64
	runtime  map[string][]byte
}

func (f *fakeStore) SaveDevice(_ types.PeerID, cert *protocol.GhostDeviceCert) error {
	f.certs = append(f.certs, cert)
	return nil
}

func (f *fakeStore) LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error {
	for _, cert := range f.certs {
		entry, err := identity.VerifyCert(cert)
		if err != nil {
			continue
		}
		if !fn(entry.DeviceID, cert) {
			break
		}
	}
	return nil
}

func (f *fakeStore) LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	for _, cert := range f.certs {
		entry, err := identity.VerifyCert(cert)
		if err == nil && entry.DeviceID == id {
			return cert, true, nil
		}
	}
	return nil, false, nil
}

func (f *fakeStore) DeleteDevice(id types.PeerID) error {
	if f.deleted == nil {
		f.deleted = make(map[types.PeerID]bool)
	}
	f.deleted[id] = true
	return nil
}

func (f *fakeStore) BlockDevice(id types.PeerID) error {
	if f.blocked == nil {
		f.blocked = make(map[types.PeerID]bool)
	}
	f.blocked[id] = true
	return nil
}

func (f *fakeStore) DeviceBlocked(id types.PeerID) (bool, error) { return f.blocked[id], nil }

func (f *fakeStore) DeviceListVersion(account types.GhostID) (uint64, error) {
	return f.versions[account], nil
}

func (f *fakeStore) SaveDeviceListVersion(account types.GhostID, version uint64) error {
	if f.versions == nil {
		f.versions = make(map[types.GhostID]uint64)
	}
	f.versions[account] = version
	return nil
}

func (f *fakeStore) SaveRuntime(key string, value []byte) error {
	if f.runtime == nil {
		f.runtime = make(map[string][]byte)
	}
	f.runtime[key] = append([]byte(nil), value...)
	return nil
}

type fakeContacts struct {
	rows []contacts.Contact
}

func (f fakeContacts) All() iter.Seq[contacts.Contact] {
	return func(yield func(contacts.Contact) bool) {
		for _, row := range f.rows {
			if !yield(row) {
				return
			}
		}
	}
}

func (fakeContacts) Saved(types.GhostID) bool { return false }

func (fakeContacts) AccountPub(types.GhostID) ([]byte, bool, error) {
	return nil, false, nil
}

type queuedList struct {
	to      types.GhostID
	payload []byte
}

type fakeQueue struct {
	queued []queuedList
}

func (f *fakeQueue) QueueDeviceList(to types.GhostID, payload []byte) (string, error) {
	f.queued = append(f.queued, queuedList{to: to, payload: append([]byte(nil), payload...)})
	return "id-" + string(to), nil
}

type fakeDispatcher struct {
	msgs []core.Msg
}

func (f *fakeDispatcher) Dispatch(msg core.Msg) {
	f.msgs = append(f.msgs, msg)
}

type fakeRevoker struct {
	target     types.PeerID
	recipients []types.PeerID
}

func (f *fakeRevoker) QueueRevoke(target types.PeerID, recipients []types.PeerID) error {
	f.target = target
	f.recipients = append([]types.PeerID(nil), recipients...)
	return nil
}

func TestBroadcastQueuesSignedListForEveryContact(t *testing.T) {
	t.Parallel()

	account := newKey(t)
	masterCert := certFor(t, account, account)
	secondaryCert := certFor(t, account, newKey(t))
	queue := new(fakeQueue)
	dispatcher := new(fakeDispatcher)
	service, err := devicelist.NewService(
		account,
		mustAccountID(t, account),
		&fakeStore{certs: []*protocol.GhostDeviceCert{masterCert, secondaryCert}},
		fakeContacts{rows: []contacts.Contact{{ID: "contact-a"}, {ID: "contact-b"}}},
		queue,
		dispatcher,
		nil,
	)
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := service.Broadcast(); err != nil {
		t.Fatal("❌", err)
	}
	if len(queue.queued) != 2 {
		t.Fatalf("❌ queued = %d, want 2", len(queue.queued))
	}
	if queue.queued[0].to != "contact-a" || queue.queued[1].to != "contact-b" {
		t.Fatalf("❌ recipients = %v, %v", queue.queued[0].to, queue.queued[1].to)
	}
	if len(dispatcher.msgs) != 2 {
		t.Fatalf("❌ dispatched = %d, want 2", len(dispatcher.msgs))
	}
	for i, msg := range dispatcher.msgs {
		queued, ok := msg.(messages.MessageQueued)
		if !ok {
			t.Fatalf("❌ dispatched message %d = %T, want messages.MessageQueued", i, msg)
		}
		if want := "id-" + string(queue.queued[i].to); queued.ID != want {
			t.Fatalf("❌ dispatched ID = %q, want %q", queued.ID, want)
		}
	}

	list := new(protocol.GhostDeviceList)
	if err := proto.Unmarshal(queue.queued[0].payload, list); err != nil {
		t.Fatal("❌", err)
	}
	entries, err := devicelist.VerifyDeviceList(list, account.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(entries) != 2 || list.GetVersion() == 0 {
		t.Fatalf("❌ list = %+v, entries = %d", list, len(entries))
	}
	if string(queue.queued[0].payload) != string(queue.queued[1].payload) {
		t.Fatal("❌ broadcast contacts received different payloads")
	}
}

func TestSendQueuesOnlyOneContact(t *testing.T) {
	t.Parallel()

	account := newKey(t)
	queue := new(fakeQueue)
	dispatcher := new(fakeDispatcher)
	service, err := devicelist.NewService(
		account,
		mustAccountID(t, account),
		&fakeStore{certs: []*protocol.GhostDeviceCert{certFor(t, account, account)}},
		fakeContacts{},
		queue,
		dispatcher,
		nil,
	)
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := service.Send("contact-a"); err != nil {
		t.Fatal("❌", err)
	}
	if len(queue.queued) != 1 || queue.queued[0].to != "contact-a" {
		t.Fatalf("❌ queued = %+v, want one message to contact-a", queue.queued)
	}
	if len(dispatcher.msgs) != 1 {
		t.Fatalf("❌ dispatched = %d, want 1", len(dispatcher.msgs))
	}
	queued, ok := dispatcher.msgs[0].(messages.MessageQueued)
	if !ok || queued.ID != "id-contact-a" {
		t.Fatalf("❌ dispatched message = %#v", dispatcher.msgs[0])
	}
}

func TestRevokeRemovesBlocksAndQueuesDestroy(t *testing.T) {
	t.Parallel()

	account := newKey(t)
	master := certFor(t, account, account)
	secondaryKey := newKey(t)
	secondary := certFor(t, account, secondaryKey)
	secondaryEntry, err := identity.VerifyCert(secondary)
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeStore{certs: []*protocol.GhostDeviceCert{master, secondary}}
	revoker := new(fakeRevoker)
	service, err := devicelist.NewService(
		account,
		mustAccountID(t, account),
		store,
		fakeContacts{rows: []contacts.Contact{{ID: "contact-a"}}},
		new(fakeQueue),
		new(fakeDispatcher),
		revoker,
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := service.Revoke(secondaryEntry.DeviceID); err != nil {
		t.Fatal("❌", err)
	}
	if !store.blocked[secondaryEntry.DeviceID] || !store.deleted[secondaryEntry.DeviceID] {
		t.Fatalf("❌ target block/delete = %v/%v", store.blocked[secondaryEntry.DeviceID], store.deleted[secondaryEntry.DeviceID])
	}
	if revoker.target != secondaryEntry.DeviceID {
		t.Fatalf("❌ destroy target = %q, want %q", revoker.target, secondaryEntry.DeviceID)
	}
	if len(revoker.recipients) != 2 {
		t.Fatalf("❌ destroy recipients = %v, want two account devices", revoker.recipients)
	}
	if string(store.runtime[devicelist.AnnouncePendingKey]) != "done" {
		t.Fatalf("❌ announce marker = %q, want done", store.runtime[devicelist.AnnouncePendingKey])
	}
}

func TestNewServiceRequiresAccountKey(t *testing.T) {
	t.Parallel()

	if _, err := devicelist.NewService(nil, "account", &fakeStore{}, fakeContacts{}, new(fakeQueue), new(fakeDispatcher), nil); err == nil {
		t.Fatal("❌ NewService accepted a secondary without the account key")
	}
}

func newKey(t *testing.T) crypto.PrivKey {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	return key
}

func certFor(t *testing.T, account, device crypto.PrivKey) *protocol.GhostDeviceCert {
	t.Helper()

	cert, err := identity.IssueCert(account, device.GetPublic(), "device", false, time.Unix(1, 0))
	if err != nil {
		t.Fatal("❌", err)
	}
	return cert
}

func mustAccountID(t *testing.T, key crypto.PrivKey) types.GhostID {
	t.Helper()

	id, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	return id
}
