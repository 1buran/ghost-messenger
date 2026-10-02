package sse

import (
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/types"
)

func TestPreviewTextFlattensAMessageBody(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain", "hello", "hello"},
		{"markup", "<b>hi</b>\nline2", "hi line2"},
		{"entities", "a &amp; b", "a & b"},
		{"collapses whitespace", "  one\n\n  two  ", "one two"},
		{"drops a script body", "<script>alert(1)</script>ok", "ok"},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := previewText(tt.input); got != tt.want {
				t.Fatalf("❌ previewText(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestPreviewTextTruncatesAtALimit(t *testing.T) {
	t.Parallel()

	got := previewText(strings.Repeat("a", previewLimit+50))
	if want := strings.Repeat("a", previewLimit) + "…"; got != want {
		t.Fatalf("❌ truncated to %d runes, want %d", len([]rune(got)), previewLimit+1)
	}

	// The cut has to land on a rune boundary, or the app gets broken UTF-8.
	multibyte := strings.Repeat("щ", previewLimit+50)
	if runes := []rune(previewText(multibyte)); len(runes) != previewLimit+1 || runes[previewLimit] != '…' {
		t.Fatalf("❌ multibyte truncation = %d runes ending in %q", len(runes), runes[len(runes)-1])
	}
}

type fakeAndroidListener struct {
	alias string
	text  string
	peer  types.GhostID
}

func (f *fakeAndroidListener) OnIncomingMessage(alias, text string, peer types.GhostID) {
	f.alias, f.text, f.peer = alias, text, peer
}

// TestBusNotifyIncomingMessageGoesToTheAndroidListenerOnly is serial: it asserts
// against the shared package-level SSEMEssageBus.
func TestBusNotifyIncomingMessageGoesToTheAndroidListenerOnly(t *testing.T) {
	for len(SSEMEssageBus) > 0 { // drop frames left by other tests
		<-SSEMEssageBus
	}

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})

	bus := NewBus(d)
	listener := &fakeAndroidListener{}
	bus.SetAndroidMessageListener(listener)

	bus.NotifyIncomingMessage("Alice", "<b>hi</b>", "peer-1")

	if listener.alias != "Alice" || listener.text != "hi" || listener.peer != "peer-1" {
		t.Fatalf("❌ listener got (%q, %q, %q), want (Alice, hi, peer-1)", listener.alias, listener.text, listener.peer)
	}
	if len(SSEMEssageBus) != 0 {
		t.Fatal("❌ NotifyIncomingMessage put a frame on the SSE bus")
	}
}

func TestBusNotifyIncomingMessageWithoutAListenerDoesNotPanic(t *testing.T) {
	t.Parallel()

	bus := NewBus(core.NewDispatcher())
	bus.NotifyIncomingMessage("Alice", "hi", "peer-1")
}
