package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type botContacts struct {
	saved savedContacts
	bots  savedContacts
	nodes map[types.GhostID]types.PeerID
}

func (f botContacts) Alias(id types.GhostID) string        { return "ghost-" + string(id) }
func (f botContacts) Saved(id types.GhostID) bool          { return f.saved[id] }
func (f botContacts) Bot(id types.GhostID) bool            { return f.bots[id] }
func (f botContacts) PeerID(id types.GhostID) types.PeerID { return f.nodes[id] }
func (f botContacts) LoadBotSpec(types.GhostID) []byte     { return nil }

func testBotContacts() botContacts {
	return botContacts{
		saved: savedContacts{"peer-1": true},
		bots:  savedContacts{"peer-1": true},
		nodes: map[types.GhostID]types.PeerID{"peer-1": "node-1"},
	}
}

func TestSendBotDispatchesFrame(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send-bot?targetID=peer-1&botCommand=%2Fstart&msgText=%2Fstart",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, testBotContacts(), fakeBotProtocol{})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingBotFrame)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingBotFrame", msg)
	}
	if msg.To != "peer-1" || msg.Frame.GetType() != protocol.GhostBot_START {
		t.Fatalf("❌ OutgoingBotFrame = (%q, %+v), want (peer-1, START)",
			msg.To, msg.Frame)
	}
}

func TestSendBotAllowsProtocolDetectedBot(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	contacts := botContacts{
		saved: savedContacts{"peer-1": true},
		bots:  savedContacts{},
		nodes: map[types.GhostID]types.PeerID{"peer-1": "node-1"},
	}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send-bot?targetID=peer-1&botCommand=%2Fstart&msgText=%2Fstart",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, contacts, fakeBotProtocol{"node-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingBotFrame)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingBotFrame", msg)
	}
	if msg.To != "peer-1" || msg.Frame.GetType() != protocol.GhostBot_START {
		t.Fatalf("❌ OutgoingBotFrame = (%q, %+v), want (peer-1, START)",
			msg.To, msg.Frame)
	}
}

func TestSendBotProtocolDetectedBotAcceptsText(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	contacts := botContacts{
		saved: savedContacts{"peer-1": true},
		bots:  savedContacts{},
		nodes: map[types.GhostID]types.PeerID{"peer-1": "node-1"},
	}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send-bot?targetID=peer-1&msgText=hello",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, contacts, fakeBotProtocol{"node-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingText)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingText", msg)
	}
	if msg.To != "peer-1" || msg.Text != "hello" {
		t.Fatalf("❌ OutgoingText = %+v, want (peer-1, hello)", msg)
	}
}

func TestSendBotDispatchesCustom(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send-bot?targetID=peer-1&botCommand=%2Fping&msgText=%2Fping+one++two",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, testBotContacts(), fakeBotProtocol{})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingBotFrame)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingBotFrame", msg)
	}
	cmd := msg.Frame.GetCommand()
	if msg.Frame.GetType() != protocol.GhostBot_CUSTOM ||
		cmd.GetName() != "/ping" || !slices.Equal(cmd.GetArgs(), []string{"one", "two"}) {
		t.Fatalf("❌ custom frame = %+v, want /ping [one two]", msg.Frame)
	}
}

func TestSendBotRejectsNonBot(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	contacts := botContacts{
		saved: savedContacts{"peer-1": true},
		bots:  savedContacts{},
		nodes: map[types.GhostID]types.PeerID{"peer-1": "node-1"},
	}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send-bot?targetID=peer-1&botCommand=%2Fstart&msgText=%2Fstart",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, contacts, fakeBotProtocol{})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched %T to a non-bot", msg)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestSendBotFallsBackToText(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send-bot?targetID=peer-1&msgText=hello",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, testBotContacts(), fakeBotProtocol{})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingText)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingText", msg)
	}
	if msg.To != "peer-1" || msg.Text != "hello" {
		t.Fatalf("❌ OutgoingText = %+v, want (peer-1, hello)", msg)
	}
}

func TestSendBotFallsBackToTextWithUnknownCommand(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send-bot?targetID=peer-1&botCommand=hello&msgText=hello",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, testBotContacts(), fakeBotProtocol{})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingText)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingText", msg)
	}
	if msg.To != "peer-1" || msg.Text != "hello" {
		t.Fatalf("❌ OutgoingText = %+v, want (peer-1, hello)", msg)
	}
}

func TestSendBotIgnoresEmptyCommand(t *testing.T) {
	t.Parallel()

	for _, target := range []string{
		"/send-bot?targetID=peer-1&msgText=%2F",
		"/send-bot?targetID=peer-1&botCommand=%2F&msgText=%2F",
	} {
		d, capture := newCaptureDispatcher(t)
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, target, nil)
		rr := httptest.NewRecorder()
		SendBot(d, testBotContacts(), fakeBotProtocol{})(rr, req)

		if rr.Code != http.StatusNoContent {
			t.Fatalf("❌ %s status = %d, want %d", target, rr.Code, http.StatusNoContent)
		}
		select {
		case msg := <-capture.got:
			t.Fatalf("❌ %s dispatched %T, want nothing", target, msg)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestSendBotRejectsUnknownContact(t *testing.T) {
	t.Parallel()

	d, _ := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send-bot?targetID=unknown&botCommand=%2Fstart&msgText=%2Fstart",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, testBotContacts(), fakeBotProtocol{})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestSendBotRejectsGet(t *testing.T) {
	t.Parallel()

	d, _ := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/send-bot?targetID=peer-1&botCommand=%2Fstart&msgText=%2Fstart",
		nil,
	)
	rr := httptest.NewRecorder()
	SendBot(d, testBotContacts(), fakeBotProtocol{})(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}
