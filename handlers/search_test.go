package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
)

func searchTestBody(t *testing.T, id string, typ protocol.GhostMessage_Type, text string) []byte {
	t.Helper()

	msg := protocol.NewTextMessage("peer-1", typ, text)
	msg.Id = id
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	return data
}

func TestSearchRendersLiteralMatches(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.Local)
	inner, err := proto.Marshal(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "deep hello inside",
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	forward, err := proto.Marshal(&protocol.GhostMessage{
		Id:   "id-forward",
		Type: protocol.GhostMessage_FORWARD,
		Text: "Forwarded from Alice",
		Blob: inner,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	image, err := proto.Marshal(protocol.NewBlobMessage("peer-1", protocol.GhostMessage_IMAGE, []byte{1}, "hello picture"))
	if err != nil {
		t.Fatal("❌", err)
	}

	items := []messages.Message{
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-a"), Data: searchTestBody(t, "id-plain", protocol.GhostMessage_TEXT, "Hello World")},
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-b"), Data: searchTestBody(t, "id-none", protocol.GhostMessage_TEXT, "nothing here")},
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-c"), Data: searchTestBody(t, "id-lower", protocol.GhostMessage_TEXT, "say hello there")},
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-d"), Data: searchTestBody(t, "id-html", protocol.GhostMessage_HTML, "<b>HELLO</b>")},
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-e"), Data: image},
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-f"), Data: forward},
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-g"), Data: searchTestBody(t, "id-control", protocol.GhostMessage_DELETE, "hello control")},
	}

	store := &fakeHistoryStore{items: items}
	roster := fakeAliaser{"peer-1": "Alice"}

	rr := httptest.NewRecorder()
	Search(store, roster, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=HELLO", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200", rr.Code)
	}
	if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("❌ Content-Type = %q", got)
	}
	if got := rr.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("❌ Cache-Control = %q, want no-store", got)
	}

	body := rr.Body.String()
	for _, want := range []string{
		"Hello World",
		"say hello there",
		"<b>HELLO</b>",
		"hello picture",
		"deep hello inside",
		`data-search-cursor="cursor-a"`,
		`data-search-cursor="cursor-c"`,
		`data-search-cursor="cursor-d"`,
		`data-search-cursor="cursor-e"`,
		`data-search-cursor="cursor-f"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ search body does not contain %q:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{"nothing here", "hello control", `data-search-cursor="cursor-g"`} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("❌ search body contains %q:\n%s", unwanted, body)
		}
	}
	if got := strings.Count(body, "data-search-cursor="); got != 5 {
		t.Fatalf("❌ rendered %d matches, want 5:\n%s", got, body)
	}

	last := -1
	for _, want := range []string{"Hello World", "say hello there", "<b>HELLO</b>", "hello picture", "deep hello inside"} {
		at := strings.Index(body, want)
		if at <= last {
			t.Fatalf("❌ %q is out of the history order:\n%s", want, body)
		}
		last = at
	}
}

func TestSearchRequiresQuery(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	Search(&fakeHistoryStore{}, fakeAliaser{}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=+", nil))

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want 400", rr.Code)
	}
}

func TestSearchMoreUsesTheOldestMatch(t *testing.T) {
	t.Parallel()

	items := make([]messages.Message, 0, historyLimit+1)
	for i := range historyLimit + 1 {
		items = append(items, messages.Message{
			Peer:      "peer-1",
			Direction: messages.Incoming,
			Timestamp: time.Now().UnixNano(),
			Cursor:    []byte("cursor-" + string(rune('a'+i))),
			Data:      searchTestBody(t, "id-"+string(rune('a'+i)), protocol.GhostMessage_TEXT, "hello"),
		})
	}

	store := &fakeHistoryStore{items: items}
	rr := httptest.NewRecorder()
	Search(store, fakeAliaser{"peer-1": "Alice"}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=hello", nil))

	body := rr.Body.String()
	for _, want := range []string{
		`hx-get="/search?before=cursor-b&amp;q=hello"`,
		`hx-sync="#chat-history:replace"`,
		`hx-target-error="#chat-history"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ search has no pagination button with %q:\n%s", want, body)
		}
	}
	if got := strings.Count(body, "data-search-cursor="); got != historyLimit {
		t.Fatalf("❌ rendered %d matches, want %d:\n%s", got, historyLimit, body)
	}
}

func TestSearchScopesToPeer(t *testing.T) {
	t.Parallel()

	store := &fakeHistoryStore{items: []messages.Message{
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: time.Now().UnixNano(), Data: searchTestBody(t, "id-one", protocol.GhostMessage_TEXT, "hello")},
	}}
	rr := httptest.NewRecorder()
	Search(store, fakeAliaser{}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=hello&peer=peer-1", nil))

	if store.peer != "peer-1" {
		t.Fatalf("❌ peer = %q, want peer-1", store.peer)
	}
}

func TestHistoryAroundCursor(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.Local)
	items := []messages.Message{
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-a"), Data: searchTestBody(t, "id-one", protocol.GhostMessage_TEXT, "one")},
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-b"), Data: searchTestBody(t, "id-two", protocol.GhostMessage_TEXT, "two")},
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Cursor: []byte("cursor-c"), Data: searchTestBody(t, "id-three", protocol.GhostMessage_TEXT, "three")},
	}
	store := &fakeHistoryStore{items: items}

	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history?peer=peer-1&at=cursor-b", nil))

	if string(store.at) != "cursor-b" {
		t.Fatalf("❌ at = %q, want cursor-b", store.at)
	}
	if store.older != historyAround || store.newer != historyAround {
		t.Fatalf("❌ window = %d/%d, want %d/%d", store.older, store.newer, historyAround, historyAround)
	}

	body := rr.Body.String()
	moreURL := `hx-get="/history?before=cursor-a&amp;day=` + at.Format(time.DateOnly) + `&amp;peer=peer-1"`
	for _, want := range []string{"one", "two", "three", moreURL} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ around body does not contain %q:\n%s", want, body)
		}
	}
}

func TestSearchDoesNotMatchMetadata(t *testing.T) {
	t.Parallel()

	// The sender and the message ID carry "peer-1", so the raw prefilter finds
	// the pattern; only the decoded visible text may confirm the match.
	store := &fakeHistoryStore{items: []messages.Message{
		{
			Peer:      "peer-1",
			Direction: messages.Incoming,
			Timestamp: time.Now().UnixNano(),
			Cursor:    []byte("cursor-a"),
			Data:      searchTestBody(t, "id-peer-1", protocol.GhostMessage_TEXT, "nothing here"),
		},
	}}

	rr := httptest.NewRecorder()
	Search(store, fakeAliaser{}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=peer-1", nil))

	body := rr.Body.String()
	if strings.Contains(body, "nothing here") || strings.Contains(body, "data-search-cursor=") {
		t.Fatalf("❌ search matched message metadata instead of its text:\n%s", body)
	}
	if !strings.Contains(body, "No matches") {
		t.Fatalf("❌ search should report no matches:\n%s", body)
	}
}

func TestSearchMatchesUnicodeCaseInsensitive(t *testing.T) {
	t.Parallel()

	store := &fakeHistoryStore{items: []messages.Message{
		{
			Peer:      "peer-1",
			Direction: messages.Incoming,
			Timestamp: time.Now().UnixNano(),
			Cursor:    []byte("cursor-a"),
			Data:      searchTestBody(t, "id-unicode", protocol.GhostMessage_TEXT, "Привет, мир"),
		},
	}}

	rr := httptest.NewRecorder()
	Search(store, fakeAliaser{}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q="+url.QueryEscape("ПРИВЕТ"), nil))

	body := rr.Body.String()
	for _, want := range []string{"Привет, мир", `data-search-cursor="cursor-a"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ search body does not contain %q:\n%s", want, body)
		}
	}
}

func TestSearchFindsFileTransferByName(t *testing.T) {
	t.Parallel()

	const fileID = "22222222-2222-4222-8222-222222222222"
	desc, err := proto.Marshal(&protocol.GhostFileTransfer{
		Name:   "holiday.mkv",
		Size:   1 << 30,
		Mime:   "video/x-matroska",
		Sha256: make([]byte, 32),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	data, err := proto.Marshal(&protocol.GhostMessage{
		Id:        fileID,
		SenderId:  "peer-1",
		Type:      protocol.GhostMessage_FILE,
		Text:      "summer",
		Blob:      desc,
		Timestamp: time.Now().Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{{
		Peer:      "peer-1",
		Direction: messages.Incoming,
		Status:    messages.Received,
		Timestamp: time.Now().UnixNano(),
		Cursor:    []byte("cursor-file"),
		Data:      data,
	}}}

	rr := httptest.NewRecorder()
	Search(store, fakeAliaser{"peer-1": "Alice"}, nil)(rr,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=holiday", nil))

	body := rr.Body.String()
	for _, want := range []string{"holiday.mkv", `data-search-cursor="cursor-file"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ search body does not contain %q:\n%s", want, body)
		}
	}
}
