package msgsync

import (
	"crypto/rand"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	storemsglog "github.com/1buran/ghost-messenger/storage/msglog"
	"github.com/1buran/ghost-messenger/types"
)

type handlerFunc func(chat types.GhostID, message *protocol.GhostMessage, payload []byte) error

func (f handlerFunc) Handle(chat types.GhostID, message *protocol.GhostMessage, payload []byte) error {
	return f(chat, message, payload)
}

func ingestTest(
	event *protocol.GhostMessagesLog,
	store Store,
	devices Devices,
	account types.GhostID,
	handle func(chat types.GhostID, message *protocol.GhostMessage, payload []byte) error,
) error {
	syncer := &Syncer{
		store: store, devices: devices, account: account, handler: handlerFunc(handle),
	}
	return syncer.ingest(event, account)
}

type fakeReplicaStore struct {
	appended *protocol.GhostMessagesLog
	chat     types.GhostID
	origin   storemsglog.OriginKey
	err      error
}

func (f *fakeReplicaStore) AppendWait(event *protocol.GhostMessagesLog) error {
	f.appended = event
	return f.err
}

func (f *fakeReplicaStore) MoveSeenUp(chat types.GhostID, origin storemsglog.OriginKey) (uint64, error) {
	f.chat = chat
	f.origin = origin
	return 1, nil
}

func (f *fakeReplicaStore) SkipSeen(chat types.GhostID, origin storemsglog.OriginKey, _ uint64) error {
	f.chat = chat
	f.origin = origin
	return f.err
}

func (f *fakeReplicaStore) SeenVector(types.GhostID) (map[storemsglog.OriginKey]uint64, error) {
	return nil, nil
}

func (f *fakeReplicaStore) Have(types.GhostID, map[storemsglog.OriginKey]uint64) (storemsglog.HaveSet, error) {
	return nil, nil
}

func TestIngestVerifiesAndApplies(t *testing.T) {
	t.Parallel()

	key, deviceID := newDeviceKey(t)
	event, message := signedEvent(t, key, deviceID, "account-a:account-b", "account-b", "hello", 1, 1)
	store := &fakeReplicaStore{}
	var appliedChat types.GhostID
	var appliedMessage *protocol.GhostMessage
	err := ingestTest(
		event,
		store,
		devicesFor(key, deviceID, "account-b"),
		"account-a",
		func(chat types.GhostID, message *protocol.GhostMessage, _ []byte) error {
			appliedChat = chat
			appliedMessage = message
			return nil
		},
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	if store.appended != event {
		t.Fatal("❌ event was not appended")
	}
	if store.chat != "account-a:account-b" ||
		store.origin.Account != "account-b" ||
		store.origin.Device != deviceID ||
		store.origin.Gen != 1 {
		t.Fatalf("❌ seen = %q/%+v", store.chat, store.origin)
	}
	if appliedChat != "account-b" || appliedMessage.GetId() != message.GetId() {
		t.Fatalf("❌ applied = %q/%p", appliedChat, appliedMessage)
	}
}

func TestIngestRejectsBadSignature(t *testing.T) {
	t.Parallel()

	key, deviceID := newDeviceKey(t)
	event, _ := signedEvent(t, key, deviceID, "account-a:account-b", "account-b", "hello", 1, 1)
	event.Sign = []byte("bad")
	store := &fakeReplicaStore{}
	err := ingestTest(
		event,
		store,
		devicesFor(key, deviceID, "account-b"),
		"account-a",
		func(types.GhostID, *protocol.GhostMessage, []byte) error { return nil },
	)
	if err == nil {
		t.Fatal("❌ bad signature was accepted")
	}
	if store.appended != nil {
		t.Fatal("❌ bad event reached the store")
	}
}

func TestIngestRejectsWrongSender(t *testing.T) {
	t.Parallel()

	key, deviceID := newDeviceKey(t)
	event, _ := signedEvent(t, key, deviceID, "account-a:account-b", "account-a", "hello", 1, 1)
	store := &fakeReplicaStore{}
	err := ingestTest(
		event,
		store,
		devicesFor(key, deviceID, "account-b"),
		"account-a",
		func(types.GhostID, *protocol.GhostMessage, []byte) error { return nil },
	)
	if err == nil {
		t.Fatal("❌ sender mismatch was accepted")
	}
}

func TestIngestRejectsNonDirectChat(t *testing.T) {
	t.Parallel()

	key, deviceID := newDeviceKey(t)
	event, _ := signedEvent(t, key, deviceID, "room", "account-b", "hello", 1, 1)
	store := &fakeReplicaStore{}
	err := ingestTest(
		event,
		store,
		devicesFor(key, deviceID, "account-b"),
		"account-a",
		func(types.GhostID, *protocol.GhostMessage, []byte) error { return nil },
	)
	if err == nil {
		t.Fatal("❌ non-direct chat was accepted")
	}
}

func TestIngestRetriesWhenApplyFails(t *testing.T) {
	t.Parallel()

	key, deviceID := newDeviceKey(t)
	event, _ := signedEvent(t, key, deviceID, "account-a:account-b", "account-b", "hello", 1, 1)
	store := &fakeReplicaStore{}
	err := ingestTest(
		event,
		store,
		devicesFor(key, deviceID, "account-b"),
		"account-a",
		func(types.GhostID, *protocol.GhostMessage, []byte) error { return errors.New("apply failed") },
	)
	if err == nil {
		t.Fatal("❌ apply failure was swallowed")
	}
	if store.appended != event {
		t.Fatal("❌ event was not committed before apply")
	}
	if store.chat != "" {
		t.Fatal("❌ seen advanced despite a failed projection")
	}
}

func devicesFor(key crypto.PrivKey, deviceID types.PeerID, account types.GhostID) Devices {
	return &fakeDevices{entries: map[types.PeerID]identity.Entry{
		deviceID: {AccountID: account, DeviceID: deviceID, DevicePub: key.GetPublic()},
	}}
}

func newDeviceKey(t *testing.T) (crypto.PrivKey, types.PeerID) {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	deviceID, err := identity.DevicePeerID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	return key, deviceID
}

func signedEvent(
	t *testing.T,
	key crypto.PrivKey,
	deviceID types.PeerID,
	chat string,
	sender types.GhostID,
	text string,
	gen, seq uint64,
) (*protocol.GhostMessagesLog, *protocol.GhostMessage) {
	t.Helper()

	message := protocol.NewTextMessage(sender, protocol.GhostMessage_TEXT, text)
	message.OriginGen = gen
	message.OriginSeq = seq
	payload, err := proto.Marshal(message)
	if err != nil {
		t.Fatal("❌", err)
	}
	sign, err := key.Sign(payload)
	if err != nil {
		t.Fatal("❌", err)
	}
	return &protocol.GhostMessagesLog{
		ChatId:   chat,
		DeviceId: string(deviceID),
		Payload:  payload,
		Sign:     sign,
	}, message
}
