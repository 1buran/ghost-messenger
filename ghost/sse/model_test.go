package sse

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/ghost/core"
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
