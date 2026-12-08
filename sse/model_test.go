package sse

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestSSEMessageModelForwardsToBus(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	model := &SSEMessage{}

	eff := model.Update(SSEMessage{Type: ErroMsg, Text: []byte("boom")})
	if eff == nil {
		t.Fatal("❌ expected a forwarding effect")
	}
	eff()

	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Error") || !strings.Contains(got, "boom") {
			t.Fatalf("❌ unexpected frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the forwarded frame")
	}
}

func TestBusNotifyGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	ctx := t.Context()

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	bus := NewBus(d)
	bus.NotifyInfo("boom")

	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Info") || !strings.Contains(got, "boom") {
			t.Fatalf("❌ unexpected frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the forwarded frame")
	}
}

func TestBusNotifyFailedGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	for len(SSEMEssageBus) > 0 {
		<-SSEMEssageBus
	}

	ctx := t.Context()

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	bus := NewBus(d)
	bus.NotifyFailed("msg-1")

	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Failed") || !strings.Contains(got, "msg-1") {
			t.Fatalf("❌ unexpected frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the forwarded frame")
	}
}

func TestBusNotifyPairingGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	for len(SSEMEssageBus) > 0 {
		<-SSEMEssageBus
	}

	ctx := t.Context()

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	bus := NewBus(d)
	peer := types.PeerID("peer-1")

	bus.PairingSucceeded(peer)
	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Paired") || !strings.Contains(got, "Devices paired") ||
			!strings.Contains(got, "dismiss") {
			t.Fatalf("❌ unexpected frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the success frame")
	}

	bus.PairingFailed(peer)
	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: PairFailed") || !strings.Contains(got, "Pairing failed") {
			t.Fatalf("❌ unexpected frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the failure frame")
	}

	bus.Devices()
	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Devices") {
			t.Fatalf("❌ unexpected frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the devices frame")
	}
}

func TestBusNotifyDeletedGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	for len(SSEMEssageBus) > 0 {
		<-SSEMEssageBus
	}

	ctx := t.Context()

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	bus := NewBus(d)
	bus.NotifyDeleted("msg-1", types.GhostID("peer-1"), "Alice", time.Unix(1, 0), false)

	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Delete") ||
			!strings.Contains(got, `hx-swap-oob="outerHTML"`) ||
			!strings.Contains(got, `data-lucide="x"`) ||
			!strings.Contains(got, "This message was deleted") {
			t.Fatalf("❌ unexpected frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the forwarded frame")
	}
}

func TestBusNotifyEditedGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	for len(SSEMEssageBus) > 0 {
		<-SSEMEssageBus
	}

	ctx := t.Context()

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	payload, err := proto.Marshal(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_TEXT,
		Id:       "msg-1",
		SenderId: "me",
		Text:     "fixed",
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	bus := NewBus(d)
	bus.NotifyEdited(messages.Message{
		Timestamp: time.Now().UnixNano(),
		Peer:      types.GhostID("peer-1"),
		Direction: messages.Outgoing,
		Status:    messages.Redacted,
		Data:      payload,
	}, "Alice")

	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Edit") ||
			!strings.Contains(got, `hx-swap-oob="outerHTML"`) ||
			!strings.Contains(got, `<span class="note" role="img" aria-label="edited" title="edited"><i data-lucide="pencil-line"></i></span>`) ||
			!strings.Contains(got, "fixed") {
			t.Fatalf("❌ unexpected frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the forwarded frame")
	}
}

func TestBusNotifyReactionGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	for len(SSEMEssageBus) > 0 {
		<-SSEMEssageBus
	}

	ctx := t.Context()

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	bus := NewBus(d)
	bus.NotifyReaction("msg-1", "ghost-1", "heart")

	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		for _, want := range []string{"event: React", "msg-1|ghost-1|heart|❤️"} {
			if !strings.Contains(got, want) {
				t.Fatalf("❌ frame does not contain %q: %s", want, got)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the forwarded frame")
	}
}

func TestBusNotifyReactionDeleteGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	for len(SSEMEssageBus) > 0 {
		<-SSEMEssageBus
	}

	ctx := t.Context()

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	bus := NewBus(d)
	bus.NotifyReactionDelete("msg-1", "ghost-1")

	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		for _, want := range []string{"event: ReactDel", "msg-1|ghost-1"} {
			if !strings.Contains(got, want) {
				t.Fatalf("❌ frame does not contain %q: %s", want, got)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the forwarded frame")
	}
}

func TestNotifyLogFrameTypes(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	for len(SSEMEssageBus) > 0 { // drop frames left by other tests
		<-SSEMEssageBus
	}

	for _, tt := range []struct {
		name     string
		level    slog.Level
		wantType string
		wantCSS  string
	}{
		{name: "error", level: slog.LevelError, wantType: "event: Error", wantCSS: "msg-error"},
		{name: "warn", level: slog.LevelWarn, wantType: "event: Warn", wantCSS: "msg-warn"},
		{name: "info", level: slog.LevelInfo, wantType: "event: Tech", wantCSS: "msg-tech"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			NotifyLog(tt.level, "boom")

			select {
			case frame := <-SSEMEssageBus:
				got := string(frame.Bytes())
				if !strings.Contains(got, tt.wantType) || !strings.Contains(got, tt.wantCSS) {
					t.Fatalf("❌ unexpected frame: %s", got)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("❌ timed out waiting for the log frame")
			}
		})
	}
}

func TestNotifyLogDelivery(t *testing.T) {
	// Serial: the test owns the shared package-level channel.
	const testTimeout = 50 * time.Millisecond

	t.Cleanup(func() {
		for len(SSEMEssageBus) > 0 {
			<-SSEMEssageBus
		}
	})

	// A free buffer takes the record at once; the exported entry point uses the
	// production timeout, which is far longer than this test may take.
	start := time.Now()
	NotifyLog(slog.LevelInfo, "boom")
	if d := time.Since(start); d >= testTimeout {
		t.Fatalf("❌ an empty buffer delayed the record by %s", d)
	}
	<-SSEMEssageBus

	for len(SSEMEssageBus) < cap(SSEMEssageBus) { // fill the buffer
		SSEMEssageBus <- SSEMessage{}
	}

	// A full buffer makes the record wait for room, but the wait is bounded: a
	// stalled consumer (or a UI that is not connected yet) must not block the
	// caller forever, so the record is dropped when the timeout expires.
	start = time.Now()
	notifyLog(slog.LevelWarn, "boom", testTimeout)
	if d := time.Since(start); d < testTimeout {
		t.Fatalf("❌ a full buffer returned after %s, want the full timeout", d)
	}
	if len(SSEMEssageBus) != cap(SSEMEssageBus) {
		t.Fatal("❌ the frame must be dropped when the timeout expires")
	}
}

func TestSSEMessageBytesPrefixesEveryLine(t *testing.T) {
	t.Parallel()

	msg := SSEMessage{Type: PresenceMsg, Text: []byte("\n<div\nclass=\"x\">\n</div>\n")}
	want := "event: Presence\ndata: \ndata: <div\ndata: class=\"x\">\ndata: </div>\ndata: \n\n"
	if got := string(msg.Bytes()); got != want {
		t.Fatalf("❌ SSE frame = %q, want %q", got, want)
	}
}

func TestBusContactsStatusGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	for len(SSEMEssageBus) > 0 {
		<-SSEMEssageBus
	}

	ctx := t.Context()
	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	bus := NewBus(d)
	bus.ContactsStatus(false)
	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Sync-Contacts") ||
			!strings.Contains(got, "Step 2. Syncing contacts...") {
			t.Fatalf("❌ unexpected pending frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the pending contacts frame")
	}

	bus.ContactsStatus(true)
	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Sync-Contacts-Done") ||
			!strings.Contains(got, "Contacts synced") ||
			!strings.Contains(got, "Restart Ghost Messenger") {
			t.Fatalf("❌ unexpected synced frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the synced contacts frame")
	}
}

func TestBusSyncMessagesFrame(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	t.Cleanup(func() {
		for len(SSEMEssageBus) > 0 {
			<-SSEMEssageBus
		}
	})

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(t.Context())

	bus := NewBus(d)
	bus.SyncMessages("peer-1")

	select {
	case frame := <-SSEMEssageBus:
		got := string(frame.Bytes())
		if !strings.Contains(got, "event: Sync-Messages") || !strings.Contains(got, "peer-1") {
			t.Fatalf("❌ unexpected sync frame: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the sync frame")
	}
}
