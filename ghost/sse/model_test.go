package sse

import (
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

func TestBusNotifyErrorGoesThroughDispatcher(t *testing.T) {
	// Serial: the test consumes from the shared package-level SSEMEssageBus.
	ctx := t.Context()

	d := core.NewDispatcher()
	d.RegisterConsumer(&SSEMessage{})
	go d.Run(ctx)

	bus := NewBus(d)
	bus.NotifyError("boom")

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
