package protocol

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/types"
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

func TestReactionMessageRoundTrip(t *testing.T) {
	t.Parallel()

	target := "123e4567-e89b-12d3-a456-426614174001"
	msg := NewTextMessage("ghost-1", GhostMessage_REACTION, target)
	msg.Blob = []byte("heart")

	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	got := new(GhostMessage)
	if err := proto.Unmarshal(payload, got); err != nil {
		t.Fatal("❌", err)
	}
	if got.GetType() != GhostMessage_REACTION || got.GetText() != target || string(got.GetBlob()) != "heart" {
		t.Fatalf("❌ got type %v, text %q, blob %q", got.GetType(), got.GetText(), got.GetBlob())
	}
}

func TestReactionDeleteMessageRoundTrip(t *testing.T) {
	t.Parallel()

	target := "123e4567-e89b-12d3-a456-426614174001"
	msg := NewTextMessage("ghost-1", GhostMessage_REACTION_DELETE, target)

	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	got := new(GhostMessage)
	if err := proto.Unmarshal(payload, got); err != nil {
		t.Fatal("❌", err)
	}
	if got.GetType() != GhostMessage_REACTION_DELETE || got.GetText() != target || len(got.GetBlob()) != 0 {
		t.Fatalf("❌ got type %v, text %q, blob %q", got.GetType(), got.GetText(), got.GetBlob())
	}
}

func TestDeleteMessageRoundTrip(t *testing.T) {
	t.Parallel()

	target := "123e4567-e89b-12d3-a456-426614174001"
	msg := NewTextMessage("ghost-1", GhostMessage_DELETE, target)

	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	got := new(GhostMessage)
	if err := proto.Unmarshal(payload, got); err != nil {
		t.Fatal("❌", err)
	}
	if got.GetType() != GhostMessage_DELETE || got.GetText() != target || len(got.GetBlob()) != 0 {
		t.Fatalf("❌ got type %v, text %q, blob %q", got.GetType(), got.GetText(), got.GetBlob())
	}
}

func TestEditMessageRoundTrip(t *testing.T) {
	t.Parallel()

	target := "123e4567-e89b-12d3-a456-426614174001"
	replacement := []byte("replacement")
	msg := NewEditMessage("ghost-1", target, replacement)

	if msg.GetType() != GhostMessage_EDIT {
		t.Fatalf("❌ Type = %v, want EDIT", msg.GetType())
	}
	if msg.GetText() != target {
		t.Fatalf("❌ Text = %q, want the target ID", msg.GetText())
	}
	if !bytes.Equal(msg.GetBlob(), replacement) {
		t.Fatalf("❌ Blob = %q, want the replacement", msg.GetBlob())
	}

	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	got := new(GhostMessage)
	if err := proto.Unmarshal(payload, got); err != nil {
		t.Fatal("❌", err)
	}
	if got.GetType() != GhostMessage_EDIT || got.GetText() != target ||
		!bytes.Equal(got.GetBlob(), replacement) {
		t.Fatalf("❌ got type %v, text %q, blob %q", got.GetType(), got.GetText(), got.GetBlob())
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

func TestWriteSignedPayloadRoundTrip(t *testing.T) {
	t.Parallel()

	priv, id := newTestKey(t)
	msg := NewTextMessage("ghost-1", GhostMessage_TEXT, "hello world")
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	sign, err := priv.Sign(payload)
	if err != nil {
		t.Fatal("❌", err)
	}

	var buf bytes.Buffer
	n, err := WriteSignedPayload(&buf, payload, sign)
	if err != nil {
		t.Fatal("❌", err)
	}
	if n != buf.Len() {
		t.Fatalf("❌ WriteSignedPayload returned %d bytes, buffer has %d", n, buf.Len())
	}

	in, err := ReadEnvelope(&buf, id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(in.Payload, payload) || !bytes.Equal(in.Sign, sign) {
		t.Fatal("❌ ReadEnvelope did not preserve the payload and signature")
	}
	if err := VerifyTransport(in); err != nil {
		t.Fatalf("❌ VerifyTransport() error = %v, want nil", err)
	}
}

func TestReadIncomingReturnsPayload(t *testing.T) {
	t.Parallel()

	priv, id := newTestKey(t)
	msg := NewTextMessage("ghost-1", GhostMessage_TEXT, "payload")

	var buf bytes.Buffer
	if _, err := Write(&buf, msg, priv); err != nil {
		t.Fatal("❌", err)
	}

	in, err := ReadIncoming(&buf, id, func(peer.ID, string) bool { return true })
	if err != nil {
		t.Fatal("❌", err)
	}
	if !proto.Equal(in.Message, msg) {
		t.Fatalf("❌ ReadIncoming message = %v, want %v", in.Message, msg)
	}
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(in.Payload, payload) {
		t.Fatal("❌ ReadIncoming payload differs from the marshaled message")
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

func TestVerifyTransportSeparatesSignatureFromSenderBinding(t *testing.T) {
	t.Parallel()

	priv, id := newTestKey(t)
	msg := NewTextMessage("ghost-other", GhostMessage_TEXT, "hello")

	var buf bytes.Buffer
	if _, err := Write(&buf, msg, priv); err != nil {
		t.Fatal("❌", err)
	}

	in, err := ReadEnvelope(&buf, id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := VerifyTransport(in); err != nil {
		t.Fatalf("❌ VerifyTransport() error = %v, want nil", err)
	}
	if err := VerifyV1(in, func(peer.ID, string) bool { return false }); !errors.Is(err, ErrSenderIDMismatch) {
		t.Fatalf("❌ VerifyV1() error = %v, want ErrSenderIDMismatch", err)
	}

	in.Sign[0] ^= 0xff
	if err := VerifyTransport(in); !errors.Is(err, ErrVerificationFailed) {
		t.Fatalf("❌ VerifyTransport() error = %v, want ErrVerificationFailed", err)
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

func TestReadRejectsOversizedFrameBeforeAllocating(t *testing.T) {
	// no t.Parallel here: the measurement must not race with the allocations of
	// the other tests.
	_, id := newTestKey(t)

	// the peer claims 4 GiB in the prefix: the frame limit has to reject it
	// before the claimed length is allocated, otherwise every such stream
	// reserves 4 GiB of the heap before the sender and the signature are even
	// checked.
	wire := make([]byte, 4)
	binary.BigEndian.PutUint32(wire, ^uint32(0))

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	_, err := Read(bytes.NewReader(wire), id, func(peer.ID, string) bool { return true })

	runtime.ReadMemStats(&after)

	if !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("❌ Read error = %v, want ErrFrameTooLarge", err)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > 1<<20 {
		t.Fatalf("❌ Read allocated %d bytes for an oversized frame, want less than 1 MiB", got)
	}
}

// fakeStream stands in for the network stream of the idle reader: the embedded
// nil interface carries the methods the test does not call.
type fakeStream struct {
	network.Stream

	body      []byte
	deadlines []time.Time
	err       error
}

func (f *fakeStream) SetReadDeadline(t time.Time) error {
	if f.err != nil {
		return f.err
	}
	f.deadlines = append(f.deadlines, t)
	return nil
}

func (f *fakeStream) Read(p []byte) (int, error) {
	if len(f.body) == 0 {
		return 0, io.EOF
	}
	n := copy(p, f.body)
	f.body = f.body[n:]
	return n, nil
}

func TestIdleReaderSetsDeadlinePerRead(t *testing.T) {
	t.Parallel()

	s := &fakeStream{body: []byte("hello")}
	r := IdleReader(s)

	p := make([]byte, 2)
	for range 3 {
		if _, err := r.Read(p); err != nil {
			t.Fatal("❌", err)
		}
	}

	if len(s.deadlines) != 3 {
		t.Fatalf("❌ %d deadlines were set, want one per read", len(s.deadlines))
	}
	for i, d := range s.deadlines {
		if left := time.Until(d); left <= 0 || left > ReadTimeout {
			t.Fatalf("❌ deadline %d is %s away, want between 0 and %s", i, left, ReadTimeout)
		}
	}
}

func TestIdleReaderReportsDeadlineFailure(t *testing.T) {
	t.Parallel()

	s := &fakeStream{body: []byte("hello"), err: errors.New("no deadline for you")}
	if _, err := IdleReader(s).Read(make([]byte, 2)); !errors.Is(err, s.err) {
		t.Fatalf("❌ Read error = %v, want the deadline error", err)
	}
}

func TestAllowedFromUnknown(t *testing.T) {
	t.Parallel()

	for _, typ := range []GhostMessage_Type{
		GhostMessage_MEET_REQUEST,
		GhostMessage_MEET_ACCEPT,
		GhostMessage_MEET_DECLINE,
		GhostMessage_MEET_UPDATE,
		GhostMessage_MEET_ACK,
		GhostMessage_MEET,
		GhostMessage_BOT,
		GhostMessage_ACK,
	} {
		if !AllowedFromUnknown(typ) {
			t.Fatalf("❌ %s must be allowed from an unknown peer", typ)
		}
	}

	for _, typ := range []GhostMessage_Type{
		GhostMessage_TEXT,
		GhostMessage_HTML,
		GhostMessage_IMAGE,
		GhostMessage_FORWARD,
		GhostMessage_EDIT,
		GhostMessage_EDIT_ACK,
		GhostMessage_SUBSCRIBE,
		GhostMessage_UNSUBSCRIBE,
		GhostMessage_FILE,
		GhostMessage_DEVICE_LIST,
	} {
		if AllowedFromUnknown(typ) {
			t.Fatalf("❌ %s must be dropped from an unknown peer", typ)
		}
	}
}

func TestIsBotProtocol(t *testing.T) {
	t.Parallel()

	for _, id := range []string{BotProtocolID, "/ghost/bot/9.9.9"} {
		if !IsBotProtocol(id) {
			t.Fatalf("❌ IsBotProtocol(%q) = false, want true", id)
		}
	}
	for _, id := range []string{ChatStreamID, FileStreamID, ""} {
		if IsBotProtocol(id) {
			t.Fatalf("❌ IsBotProtocol(%q) = true, want false", id)
		}
	}
}

func TestValidBotManifest(t *testing.T) {
	t.Parallel()

	valid := &GhostBotManifest_Command{
		Name: "/start",
		Desc: "start the bot",
		Type: GhostBot_START,
	}
	tooMany := make([]*GhostBotManifest_Command, domain.MaxBotCommands+1)
	for i := range tooMany {
		tooMany[i] = valid
	}

	tests := []struct {
		name     string
		manifest *GhostBotManifest
		wantErr  string
	}{
		{
			name: "valid manifest",
			manifest: &GhostBotManifest{
				Room:     "room",
				Commands: []*GhostBotManifest_Command{valid},
			},
		},
		{
			name:    "nil manifest",
			wantErr: "bot manifest is nil",
		},
		{
			name:     "no commands",
			manifest: &GhostBotManifest{},
			wantErr:  "bot manifest has no commands",
		},
		{
			name:     "too many commands",
			manifest: &GhostBotManifest{Commands: tooMany},
			wantErr:  "bot manifest has too many commands",
		},
		{
			name: "room too long",
			manifest: &GhostBotManifest{
				Room:     strings.Repeat("x", maxBotRoomLength+1),
				Commands: []*GhostBotManifest_Command{valid},
			},
			wantErr: "bot manifest room is too long",
		},
		{
			name: "nil command",
			manifest: &GhostBotManifest{
				Commands: []*GhostBotManifest_Command{nil},
			},
			wantErr: "bot manifest command 0 is nil",
		},
		{
			name: "invalid command name",
			manifest: &GhostBotManifest{
				Commands: []*GhostBotManifest_Command{{Name: "start", Type: GhostBot_START}},
			},
			wantErr: `bot manifest command 0 has an invalid name "start"`,
		},
		{
			name: "duplicate command",
			manifest: &GhostBotManifest{
				Commands: []*GhostBotManifest_Command{valid, {Name: "/start", Type: GhostBot_START}},
			},
			wantErr: `bot manifest command "/start" is duplicated`,
		},
		{
			name: "arg too long",
			manifest: &GhostBotManifest{
				Commands: []*GhostBotManifest_Command{{
					Name: "/ping",
					Arg:  strings.Repeat("x", maxBotCommandArg+1),
					Type: GhostBot_CUSTOM,
				}},
			},
			wantErr: `bot manifest command "/ping" arg is too long`,
		},
		{
			name: "description too long",
			manifest: &GhostBotManifest{
				Commands: []*GhostBotManifest_Command{{
					Name: "/ping",
					Desc: strings.Repeat("x", maxBotCommandDesc+1),
					Type: GhostBot_CUSTOM,
				}},
			},
			wantErr: `bot manifest command "/ping" description is too long`,
		},
		{
			name: "manifest frame type as command",
			manifest: &GhostBotManifest{
				Commands: []*GhostBotManifest_Command{{Name: "/start", Type: GhostBot_MANIFEST}},
			},
			wantErr: `bot manifest command "/start": frame type MANIFEST is not a command`,
		},
		{
			name: "unknown command type",
			manifest: &GhostBotManifest{
				Commands: []*GhostBotManifest_Command{{Name: "/start", Type: GhostBot_Type(99)}},
			},
			wantErr: `bot manifest command "/start": unknown type 99`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := ValidBotManifest(tt.manifest)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("❌ ValidBotManifest() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("❌ ValidBotManifest() = nil, want error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("❌ ValidBotManifest() error = %q, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestUnmarshalBotManifestReportsValidationError(t *testing.T) {
	t.Parallel()

	data, err := proto.Marshal(&GhostBotManifest{
		Commands: []*GhostBotManifest_Command{{Name: "start", Type: GhostBot_START}},
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := UnmarshalBotManifest(data); err == nil || !strings.Contains(err.Error(), "invalid name") {
		t.Fatalf("❌ UnmarshalBotManifest() error = %v, want the validation error", err)
	}
}
