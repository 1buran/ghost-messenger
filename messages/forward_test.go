package messages

import (
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/protocol"
)

func TestForwardInnerAcceptsRenderableTypes(t *testing.T) {
	t.Parallel()

	tests := []*protocol.GhostMessage{
		{Type: protocol.GhostMessage_TEXT, Text: "hello"},
		{Type: protocol.GhostMessage_HTML, Text: "<b>hi</b>"},
		{Type: protocol.GhostMessage_IMAGE, Blob: []byte{1, 2, 3}, Text: "pic"},
	}
	for _, src := range tests {
		payload, err := proto.Marshal(src)
		if err != nil {
			t.Fatal("❌", err)
		}
		inner, err := ForwardInner(payload)
		if err != nil {
			t.Fatalf("❌ ForwardInner rejected %v: %v", src.GetType(), err)
		}
		if inner.GetType() != src.GetType() || inner.GetText() != src.GetText() {
			t.Fatalf("❌ ForwardInner = %v %q, want %v %q", inner.GetType(), inner.GetText(), src.GetType(), src.GetText())
		}
	}
}

func TestForwardInnerRejectsInvalidContent(t *testing.T) {
	t.Parallel()

	nested, err := proto.Marshal(&protocol.GhostMessage{Type: protocol.GhostMessage_FORWARD, Text: "nested"})
	if err != nil {
		t.Fatal("❌", err)
	}

	tests := []struct {
		name string
		blob []byte
	}{
		{name: "empty"},
		{name: "garbage", blob: []byte("not protobuf")},
		{name: "nested forward", blob: nested},
		{name: "empty text", blob: mustMarshal(t, &protocol.GhostMessage{Type: protocol.GhostMessage_TEXT})},
		{name: "empty image", blob: mustMarshal(t, &protocol.GhostMessage{Type: protocol.GhostMessage_IMAGE})},
		{name: "ack", blob: mustMarshal(t, &protocol.GhostMessage{Type: protocol.GhostMessage_ACK, Text: "id"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ForwardInner(tt.blob); err == nil {
				t.Fatal("❌ ForwardInner accepted invalid content")
			}
		})
	}
}

func TestForwardContentFlattensAndStripsMetadata(t *testing.T) {
	t.Parallel()

	innerPayload := mustMarshal(t, &protocol.GhostMessage{
		Type:      protocol.GhostMessage_HTML,
		Id:        "inner-id",
		SenderId:  "inner-sender",
		Timestamp: 123,
		Text:      "<div>digest</div>",
	})
	src := &protocol.GhostMessage{
		Type:      protocol.GhostMessage_FORWARD,
		Id:        "outer-id",
		SenderId:  "forwarder",
		Timestamp: 456,
		Text:      "Forwarded from Alice · 15:25",
		Blob:      innerPayload,
	}

	inner, note, err := ForwardContent(src)
	if err != nil {
		t.Fatal("❌ ForwardContent rejected a valid forward:", err)
	}
	if note != src.GetText() {
		t.Fatalf("❌ note = %q, want %q", note, src.GetText())
	}
	if inner.GetType() != protocol.GhostMessage_HTML || inner.GetText() != "<div>digest</div>" {
		t.Fatalf("❌ inner = %v %q", inner.GetType(), inner.GetText())
	}
	if inner.GetId() != "" || inner.GetSenderId() != "" || inner.GetTimestamp() != 0 {
		t.Fatalf("❌ inner metadata leaked: id=%q sender=%q ts=%d", inner.GetId(), inner.GetSenderId(), inner.GetTimestamp())
	}
}

func TestForwardNote(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.October, 20, 12, 34, 0, 0, time.Local)
	if got, want := ForwardNote("Alice", at.Unix()), "Forwarded from Alice · 12:34"; got != want {
		t.Fatalf("❌ ForwardNote = %q, want %q", got, want)
	}
	if got, want := ForwardNote("  ", 0), "Forwarded from unknown"; got != want {
		t.Fatalf("❌ ForwardNote = %q, want %q", got, want)
	}

	long := ForwardNote(strings.Repeat("a", forwardNoteLimit+50), 0)
	if len([]rune(long)) != forwardNoteLimit+1 { // the limit plus the ellipsis
		t.Fatalf("❌ long note has %d runes, want %d", len([]rune(long)), forwardNoteLimit+1)
	}
}

func mustMarshal(t *testing.T, msg *protocol.GhostMessage) []byte {
	t.Helper()
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	return payload
}
