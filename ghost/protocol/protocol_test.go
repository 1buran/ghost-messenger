package protocol

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/ghost/types"
)

func TestNewTextMessage(t *testing.T) {
	t.Parallel()

	msg := NewTextMessage("ghost-1", GhostMessage_TEXT, "hello")

	if msg.GetType() != GhostMessage_TEXT {
		t.Fatalf("❌ Type = %v, want TEXT", msg.GetType())
	}
	if msg.GetText() != "hello" {
		t.Fatalf("❌ Text = %q, want hello", msg.GetText())
	}
	if msg.GetSenderId() != "ghost-1" {
		t.Fatalf("❌ SenderId = %q, want ghost-1", msg.GetSenderId())
	}
	if msg.GetId() == "" {
		t.Fatal("❌ Id is empty, want a generated UUID")
	}
	if msg.GetTimestamp() == 0 {
		t.Fatal("❌ Timestamp is zero, want the current Unix time")
	}
	if got := msg.SenderID(); got != types.GhostID("ghost-1") {
		t.Fatalf("❌ SenderID() = %q, want ghost-1", got)
	}
}

func TestNewBlobMessage(t *testing.T) {
	t.Parallel()

	msg := NewBlobMessage("ghost-1", GhostMessage_IMAGE, []byte{1, 2, 3}, "pic")

	if msg.GetType() != GhostMessage_IMAGE {
		t.Fatalf("❌ Type = %v, want IMAGE", msg.GetType())
	}
	if !bytes.Equal(msg.GetBlob(), []byte{1, 2, 3}) {
		t.Fatalf("❌ Blob = %v, want [1 2 3]", msg.GetBlob())
	}
	if msg.GetText() != "pic" {
		t.Fatalf("❌ Text = %q, want pic", msg.GetText())
	}
}

func newTestKey(t *testing.T) (crypto.PrivKey, peer.ID) {
	t.Helper()

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	id, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		t.Fatal("❌", err)
	}
	return priv, id
}

func TestWriteReadRoundTrip(t *testing.T) {
	t.Parallel()

	priv, id := newTestKey(t)
	msg := NewTextMessage("ghost-1", GhostMessage_TEXT, "hello world")

	var buf bytes.Buffer
	n, err := Write(&buf, msg, priv)
	if err != nil {
		t.Fatal("❌", err)
	}
	if n != buf.Len() {
		t.Fatalf("❌ Write returned %d bytes, buffer has %d", n, buf.Len())
	}

	got, err := Read(&buf, id, func(peer.ID, string) bool { return true })
	if err != nil {
		t.Fatal("❌", err)
	}
	if !proto.Equal(got, msg) {
		t.Fatalf("❌ Read message = %v, want %v", got, msg)
	}
}

func TestReadRejectsSenderMismatch(t *testing.T) {
	t.Parallel()

	priv, id := newTestKey(t)
	msg := NewTextMessage("ghost-1", GhostMessage_TEXT, "hello")

	var buf bytes.Buffer
	if _, err := Write(&buf, msg, priv); err != nil {
		t.Fatal("❌", err)
	}

	_, err := Read(&buf, id, func(peer.ID, string) bool { return false })
	if !errors.Is(err, ErrSenderIDMismatch) {
		t.Fatalf("❌ Read error = %v, want ErrSenderIDMismatch", err)
	}
}

func TestReadRejectsTamperedSignature(t *testing.T) {
	t.Parallel()

	priv, id := newTestKey(t)
	msg := NewTextMessage("ghost-1", GhostMessage_TEXT, "hello")

	var buf bytes.Buffer
	if _, err := Write(&buf, msg, priv); err != nil {
		t.Fatal("❌", err)
	}

	data := buf.Bytes()
	data[len(data)-1] ^= 0xff // corrupt the signature (last envelope field)

	_, err := Read(bytes.NewReader(data), id, func(peer.ID, string) bool { return true })
	if !errors.Is(err, ErrVerificationFailed) {
		t.Fatalf("❌ Read error = %v, want ErrVerificationFailed", err)
	}
}

func TestReadRejectsShortInput(t *testing.T) {
	t.Parallel()

	_, id := newTestKey(t)

	_, err := Read(bytes.NewReader([]byte{1, 2}), id, func(peer.ID, string) bool { return true })
	if err == nil {
		t.Fatal("❌ Read succeeded on a short input, want error")
	}
}
