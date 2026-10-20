package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeHistoryStore struct {
	items []messages.Message
	err   error
	limit int
}

func (s *fakeHistoryStore) FeedMessages(_ []byte, limit int) ([]messages.Message, error) {
	s.limit = limit
	return s.items, s.err
}

type fakeAliasSource map[types.GhostID]string

func (s fakeAliasSource) Alias(id types.GhostID) string { return s[id] }

func TestHistoryRendersTheFeed(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.October, 20, 12, 34, 0, 0, time.Local)
	incoming, err := proto.Marshal(protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello\nworld"))
	if err != nil {
		t.Fatal("❌", err)
	}
	outgoing, err := proto.Marshal(protocol.NewTextMessage("me", protocol.GhostMessage_HTML, "<b>hi</b>"))
	if err != nil {
		t.Fatal("❌", err)
	}
	image, err := proto.Marshal(protocol.NewBlobMessage("me", protocol.GhostMessage_IMAGE, []byte{1, 2, 3}, "pic"))
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeHistoryStore{items: []messages.Message{
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Data: incoming},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Delivered, Timestamp: at.UnixNano(), Data: outgoing},
		{Peer: "peer-1", Direction: messages.Outgoing, Timestamp: at.UnixNano(), Data: image},
		{Peer: "peer-1", Direction: messages.Incoming, Data: []byte("not a message")},
	}}
	roster := fakeAliasSource{"peer-1": "Alice"}

	rr := httptest.NewRecorder()
	History(store, roster)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200", rr.Code)
	}
	if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("❌ Content-Type = %q", got)
	}
	if store.limit != historyLimit {
		t.Fatalf("❌ limit = %d, want %d", store.limit, historyLimit)
	}

	body := rr.Body.String()
	for _, want := range []string{
		`class="msg-chat is-in"`,
		`hello<br>world`,
		`[Alice]`,
		`class="msg-chat is-out ack"`,
		`<b>hi</b>`,
		`AQID`,
		`pic`,
		at.Format(time.TimeOnly),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ history body does not contain %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "not a message") {
		t.Fatal("❌ invalid stored payload was rendered")
	}
}

func TestHistoryReturnsStorageError(t *testing.T) {
	t.Parallel()

	store := &fakeHistoryStore{err: errors.New("storage failed")}
	rr := httptest.NewRecorder()
	History(store, fakeAliasSource{})(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want 500", rr.Code)
	}
}

func TestHistoryFallsBackToPeerID(t *testing.T) {
	t.Parallel()

	body, err := proto.Marshal(protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello"))
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{{
		Peer: "peer-1", Direction: messages.Incoming, Timestamp: time.Now().UnixNano(), Data: body,
	}}}

	rr := httptest.NewRecorder()
	History(store, fakeAliasSource{})(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	if !strings.Contains(rr.Body.String(), "[peer-1]") {
		t.Fatalf("❌ history body does not use the peer ID fallback:\n%s", rr.Body.String())
	}
}
