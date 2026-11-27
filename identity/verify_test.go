package identity

import (
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/protocol"
)

func newTestIncoming(tb testing.TB, sender string, device crypto.PrivKey) *protocol.Incoming {
	tb.Helper()

	msg := &protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        "123e4567-e89b-12d3-a456-426614174000",
		SenderId:  sender,
		Text:      "hello",
		Timestamp: 1,
	}
	payload, err := proto.Marshal(msg)
	if err != nil {
		tb.Fatalf("failed to marshal message: %v", err)
	}
	sign, err := device.Sign(payload)
	if err != nil {
		tb.Fatalf("failed to sign message: %v", err)
	}

	return &protocol.Incoming{
		Message: msg,
		Payload: payload,
		Peer:    newTestPeerID(tb, device.GetPublic()),
		Sign:    sign,
	}
}

func TestVerifyEntryAndRepo(t *testing.T) {
	t.Parallel()

	account := newTestKey(t)
	device := newTestKey(t)
	accountID, err := AccountID(account.GetPublic())
	if err != nil {
		t.Fatalf("AccountID() error = %v", err)
	}
	repo := NewRepo()
	entry, err := VerifyCert(newTestCert(t, account, device.GetPublic()))
	if err != nil {
		t.Fatalf("VerifyCert() error = %v", err)
	}
	repo.Save(entry)

	got, ok := repo.Get(entry.AccountID, entry.DeviceID)
	if !ok {
		t.Fatal("Repo.Get() = false, want true")
	}
	if got.DeviceID != entry.DeviceID || got.AccountID != entry.AccountID {
		t.Fatalf("Repo.Get() = %+v, want %+v", got, entry)
	}

	in := newTestIncoming(t, string(accountID), device)
	if err := VerifyEntry(in, entry); err != nil {
		t.Fatalf("VerifyEntry() error = %v", err)
	}

	wrongSender := newTestIncoming(t, "wrong-account", device)
	if err := VerifyEntry(wrongSender, entry); !errors.Is(err, ErrSenderMismatch) {
		t.Fatalf("VerifyEntry() error = %v, want %v", err, ErrSenderMismatch)
	}

	wrongTransport := newTestIncoming(t, string(accountID), device)
	wrongTransport.Peer = newTestPeerID(t, newTestKey(t).GetPublic())
	if err := VerifyEntry(wrongTransport, entry); !errors.Is(err, ErrTransportMismatch) {
		t.Fatalf("VerifyEntry() error = %v, want %v", err, ErrTransportMismatch)
	}

	badSign := newTestIncoming(t, string(accountID), device)
	badSign.Sign = append([]byte(nil), badSign.Sign...)
	badSign.Sign[0] ^= 0xff
	if err := VerifyEntry(badSign, entry); !errors.Is(err, protocol.ErrVerificationFailed) {
		t.Fatalf("VerifyEntry() error = %v, want %v", err, protocol.ErrVerificationFailed)
	}

	if err := VerifyEntry(in, Entry{}); !errors.Is(err, ErrNoDeviceEntry) {
		t.Fatalf("VerifyEntry(empty entry) error = %v, want %v", err, ErrNoDeviceEntry)
	}
}
