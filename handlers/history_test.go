package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeHistoryStore struct {
	items  []messages.Message
	err    error
	before []byte
	peer   types.GhostID
	limit  int
	loaded bool
	at     []byte
	older  int
	newer  int
}

func (s *fakeHistoryStore) FeedMessages(before []byte, limit int) ([]messages.Message, error) {
	s.before = before
	s.limit = limit
	return s.items, s.err
}

func (s *fakeHistoryStore) LoadMessages(peer types.GhostID, before []byte, limit int) ([]messages.Message, error) {
	s.peer = peer
	s.before = before
	s.limit = limit
	s.loaded = true
	return s.items, s.err
}

func (s *fakeHistoryStore) AroundMessages(peer types.GhostID, cursor []byte, older, newer int) ([]messages.Message, error) {
	s.peer = peer
	s.at = cursor
	s.older = older
	s.newer = newer
	return s.items, s.err
}

func (s *fakeHistoryStore) HistoryMessage(id []byte) (messages.Message, error) {
	for _, item := range s.items {
		msg := new(protocol.GhostMessage)
		if proto.Unmarshal(item.Data, msg) == nil && msg.GetId() == string(id) {
			return item, nil
		}
	}
	return messages.Message{}, messages.ErrNotFound
}

func (s *fakeHistoryStore) AfterMessages(peer types.GhostID, after []byte, limit int) ([]messages.Message, error) {
	s.peer = peer
	s.before = after
	s.limit = limit
	return s.items, s.err
}

func (s *fakeHistoryStore) SearchMessages(peer types.GhostID, before []byte, limit int, prefilter func([]byte) bool, keep func(messages.Message) bool) ([]messages.Message, error) {
	s.peer = peer
	s.before = before
	s.limit = limit
	filtered := make([]messages.Message, 0, len(s.items))
	for _, item := range s.items {
		if !prefilter(item.Data) {
			continue
		}
		if keep(item) {
			filtered = append(filtered, item)
		}
	}
	return filtered, s.err
}

type fakeAliaser map[types.GhostID]string

func (s fakeAliaser) Alias(id types.GhostID) string { return s[id] }

type fakeFileState map[string]bool

func (s fakeFileState) Ready(fileID string) bool { return s[fileID] }

func (s fakeFileState) Progress(string, string, []byte) int64 { return 0 }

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
	deletedIn, err := proto.Marshal(&protocol.GhostMessage{
		Id: "id-deleted-in", SenderId: "peer-1", Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	deletedOut, err := proto.Marshal(&protocol.GhostMessage{
		Id: "id-deleted-out", SenderId: "me", Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	deleteControl, err := proto.Marshal(protocol.NewTextMessage("me", protocol.GhostMessage_DELETE, "control-payload"))
	if err != nil {
		t.Fatal("❌", err)
	}
	redactedIn := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "redacted incoming")
	redactedIn.Id = "id-redacted-in"
	redactedInData, err := proto.Marshal(redactedIn)
	if err != nil {
		t.Fatal("❌", err)
	}
	redactedOut := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "redacted outgoing")
	redactedOut.Id = "id-redacted-out"
	redactedOutData, err := proto.Marshal(redactedOut)
	if err != nil {
		t.Fatal("❌", err)
	}
	editControl, err := proto.Marshal(protocol.NewTextMessage("me", protocol.GhostMessage_EDIT, "edit-control-payload"))
	if err != nil {
		t.Fatal("❌", err)
	}
	reactionControl, err := proto.Marshal(&protocol.GhostMessage{
		Id:        "id-reaction-control",
		SenderId:  "me",
		Type:      protocol.GhostMessage_REACTION,
		Text:      "reaction-control-payload",
		Blob:      []byte("heart"),
		Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	reactionDeleteControl, err := proto.Marshal(&protocol.GhostMessage{
		Id:        "id-reaction-delete-control",
		SenderId:  "me",
		Type:      protocol.GhostMessage_REACTION_DELETE,
		Text:      "reaction-delete-control-payload",
		Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeHistoryStore{items: []messages.Message{
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: at.UnixNano(), Data: incoming},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Delivered, Timestamp: at.UnixNano(), Data: outgoing},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Failed, Timestamp: at.UnixNano(), Data: outgoing},
		{Peer: "peer-1", Direction: messages.Outgoing, Timestamp: at.UnixNano(), Data: image},
		{Peer: "peer-1", Direction: messages.Incoming, Status: messages.Deleted, Timestamp: at.UnixNano(), Data: deletedIn},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Deleted, Timestamp: at.UnixNano(), Data: deletedOut},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Delivered, Timestamp: at.UnixNano(), Data: deleteControl},
		{Peer: "peer-1", Direction: messages.Incoming, Status: messages.Redacted, Timestamp: at.UnixNano(), Data: redactedInData},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.RedactedDelivered, Timestamp: at.UnixNano(), Data: redactedOutData},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Delivered, Timestamp: at.UnixNano(), Data: editControl},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Delivered, Timestamp: at.UnixNano(), Data: reactionControl},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Delivered, Timestamp: at.UnixNano(), Data: reactionDeleteControl},
		{Peer: "peer-1", Direction: messages.Incoming, Data: []byte("not a message")},
	}}
	roster := fakeAliaser{"peer-1": "Alice"}

	rr := httptest.NewRecorder()
	History(store, roster, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200", rr.Code)
	}
	if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("❌ Content-Type = %q", got)
	}
	if store.limit != historyLimit+1 {
		t.Fatalf("❌ limit = %d, want %d", store.limit, historyLimit+1)
	}

	body := rr.Body.String()
	if got := strings.Count(body, `class="msg-chat`); got != 8 {
		t.Fatalf("❌ rendered %d messages, want 8:\n%s", got, body)
	}
	if got := strings.Count(body, `class="day-sep"`); got != 1 {
		t.Fatalf("❌ rendered %d day rules, want 1:\n%s", got, body)
	}
	for _, want := range []string{
		`class="msg-chat is-in"`,
		`hello<br>world`,
		`Alice`,
		`class="msg-chat is-out ack"`,
		`class="msg-chat is-out failed"`,
		`<b>hi</b>`,
		`AQID`,
		`pic`,
		`class="msg-chat is-in deleted"`,
		`class="msg-chat is-out deleted"`,
		`id="msg-id-deleted-in"`,
		`id="msg-id-deleted-out"`,
		`This message was deleted`,
		`<i data-lucide="x"></i>`,
		`id="msg-id-redacted-in"`,
		`id="msg-id-redacted-out"`,
		`redacted incoming`,
		`redacted outgoing`,
		`<span class="note" role="img" aria-label="edited" title="edited"><i data-lucide="pencil-line"></i></span>`,
		at.Format(time.TimeOnly),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ history body does not contain %q:\n%s", want, body)
		}
	}
	if got := strings.Count(body, `<span class="note" role="img" aria-label="edited" title="edited"><i data-lucide="pencil-line"></i></span>`); got != 2 {
		t.Fatalf("❌ rendered %d edit markers, want 2", got)
	}
	if !strings.Contains(body, `<div id="msg-id-redacted-out" data-msg-id="id-redacted-out" data-peer="peer-1" class="msg-chat is-out ack"`) {
		t.Fatalf("❌ a delivered edit lost its ack state:\n%s", body)
	}
	for _, unwanted := range []string{
		"not a message",
		"control-payload",
		"edit-control-payload",
		"reaction-control-payload",
		"reaction-delete-control-payload",
		`hx-post="/edit"`,
	} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("❌ history body contains %q:\n%s", unwanted, body)
		}
	}
}

func TestHistoryRendersIncomingHTMLWide(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.October, 20, 12, 34, 0, 0, time.Local)
	msg := protocol.NewTextMessage("peer-1", protocol.GhostMessage_HTML, `<div class="post">digest</div>`)
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeHistoryStore{items: []messages.Message{{
		Peer:      "peer-1",
		Direction: messages.Incoming,
		Timestamp: at.UnixNano(),
		Data:      data,
		Reactions: map[types.GhostID]string{"peer-1": "heart"},
	}}}

	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	body := rr.Body.String()
	for _, want := range []string{
		`class="msg-chat is-in flex-wrap"`,
		`class="msg-meta"`,
		`class="txt basis-full"`,
		`<div class="post">digest</div>`,
		`data-code="heart"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ history body does not contain %q:\n%s", want, body)
		}
	}
	meta := strings.Index(body, `class="msg-meta"`)
	txt := strings.Index(body, `class="txt basis-full"`)
	if meta == -1 || txt == -1 || meta > txt {
		t.Fatalf("❌ history body should put the meta before the HTML body:\n%s", body)
	}
}

func TestHistoryAttachesReactionsToTheirMessage(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.October, 20, 12, 34, 0, 0, time.Local)
	text := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello")
	textData, err := proto.Marshal(text)
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeHistoryStore{
		items: []messages.Message{
			{
				Peer:      "peer-1",
				Direction: messages.Incoming,
				Timestamp: at.UnixNano(),
				Data:      textData,
				Reactions: map[types.GhostID]string{"peer-1": "heart", "me": "heart"},
			},
		},
	}

	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	body := rr.Body.String()
	if got := strings.Count(body, "class=\"msg-chat"); got != 1 {
		t.Fatalf("❌ rendered %d message rows, want 1:\n%s", got, body)
	}
	for _, want := range []string{`class="reactions"`, `data-code="heart"`, `<span class="reaction-count">2</span>`, "hello"} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ history body does not contain %q:\n%s", want, body)
		}
	}
}

func TestHistoryRendersMoreButton(t *testing.T) {
	t.Parallel()

	at := time.Now()
	items := make([]messages.Message, 0, historyLimit+1)
	for i := range historyLimit + 1 {
		data, err := proto.Marshal(protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello"))
		if err != nil {
			t.Fatal("❌", err)
		}
		items = append(items, messages.Message{
			Cursor:    []byte("cursor-" + string(rune('a'+i))),
			Peer:      "peer-1",
			Direction: messages.Incoming,
			Timestamp: at.UnixNano(),
			Data:      data,
		})
	}

	store := &fakeHistoryStore{items: items}
	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	body := rr.Body.String()
	moreURL := `hx-get="/history?before=cursor-b&amp;day=` + at.Format(time.DateOnly) + `"`
	if !strings.Contains(body, "history-more") || !strings.Contains(body, moreURL) {
		t.Fatalf("❌ history has no pagination button:\n%s", body)
	}
	if got := strings.Count(body, `class="msg-chat`); got != historyLimit {
		t.Fatalf("❌ rendered %d messages, want %d", got, historyLimit)
	}
	if string(store.before) != "" {
		t.Fatalf("❌ initial before = %q, want empty", store.before)
	}
}

func TestHistoryUsesBeforeCursor(t *testing.T) {
	t.Parallel()

	store := &fakeHistoryStore{}
	rr := httptest.NewRecorder()
	History(store, fakeAliaser{}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history?before=cursor-z", nil))

	if string(store.before) != "cursor-z" {
		t.Fatalf("❌ before = %q, want cursor-z", store.before)
	}
	if rr.Body.Len() != 0 {
		t.Fatalf("❌ empty history rendered %q", rr.Body.String())
	}
}

func TestHistoryLoadsPeer(t *testing.T) {
	t.Parallel()

	body, err := proto.Marshal(protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "direct"))
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{{
		Peer: "peer-1", Direction: messages.Incoming, Timestamp: time.Now().UnixNano(), Data: body,
	}}}

	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history?peer=peer-1", nil))

	if !store.loaded {
		t.Fatal("❌ LoadMessages was not called")
	}
	if store.peer != "peer-1" {
		t.Fatalf("❌ peer = %q, want peer-1", store.peer)
	}
	if !strings.Contains(rr.Body.String(), "direct") {
		t.Fatalf("❌ history body does not contain the direct message:\n%s", rr.Body.String())
	}
}

func TestHistoryPeerPaginationKeepsPeer(t *testing.T) {
	t.Parallel()

	at := time.Now()
	items := make([]messages.Message, 0, historyLimit+1)
	for i := range historyLimit + 1 {
		data, err := proto.Marshal(protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello"))
		if err != nil {
			t.Fatal("❌", err)
		}
		items = append(items, messages.Message{
			Cursor:    []byte("cursor-" + string(rune('a'+i))),
			Peer:      "peer-1",
			Direction: messages.Incoming,
			Timestamp: at.UnixNano(),
			Data:      data,
		})
	}

	store := &fakeHistoryStore{items: items}
	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history?peer=peer-1", nil))

	moreURL := `hx-get="/history?before=cursor-b&amp;day=` + at.Format(time.DateOnly) + `&amp;peer=peer-1"`
	if !strings.Contains(rr.Body.String(), moreURL) {
		t.Fatalf("❌ peer pagination URL is wrong:\n%s", rr.Body.String())
	}
}

func TestHistoryReturnsStorageError(t *testing.T) {
	t.Parallel()

	store := &fakeHistoryStore{err: errors.New("storage failed")}
	rr := httptest.NewRecorder()
	History(store, fakeAliaser{}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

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
	History(store, fakeAliaser{}, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	if !strings.Contains(rr.Body.String(), ">peer-1</span>") {
		t.Fatalf("❌ history body does not use the peer ID fallback:\n%s", rr.Body.String())
	}
}

func TestHistoryRendersForwards(t *testing.T) {
	t.Parallel()

	inner, err := proto.Marshal(&protocol.GhostMessage{
		Type: protocol.GhostMessage_HTML,
		Text: `<div class="post">digest</div>`,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	makeForward := func(id string) []byte {
		body, err := proto.Marshal(&protocol.GhostMessage{
			Type: protocol.GhostMessage_FORWARD,
			Id:   id,
			Text: "Forwarded from Alice · 15:25",
			Blob: inner,
		})
		if err != nil {
			t.Fatal("❌", err)
		}
		return body
	}

	store := &fakeHistoryStore{items: []messages.Message{
		{Peer: "peer-1", Direction: messages.Incoming, Timestamp: time.Now().UnixNano(), Data: makeForward("forward-in")},
		{Peer: "peer-1", Direction: messages.Outgoing, Status: messages.Delivered, Timestamp: time.Now().UnixNano(), Data: makeForward("forward-out")},
	}}
	roster := fakeAliaser{"peer-1": "Alice"}

	rr := httptest.NewRecorder()
	History(store, roster, nil)(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	body := rr.Body.String()
	for _, want := range []string{
		"Forwarded from Alice · 15:25",
		`<div class="post">digest</div>`,
		`data-msg-id="forward-in"`,
		`id="msg-forward-out"`,
		"is-forward",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ history body does not contain %q:\n%s", want, body)
		}
	}
}

func TestHistoryRendersFileTransfer(t *testing.T) {
	t.Parallel()

	const fileID = "11111111-1111-4111-8111-111111111111"
	at := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.Local)
	desc, err := proto.Marshal(&protocol.GhostFileTransfer{
		Name:   "film.mkv",
		Size:   18_000_000_000,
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
		Text:      "the film",
		Blob:      desc,
		Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{{
		Peer:      "peer-1",
		Direction: messages.Incoming,
		Status:    messages.Received,
		Timestamp: at.UnixNano(),
		Data:      data,
	}}}

	t.Run("receiving", func(t *testing.T) {
		rr := httptest.NewRecorder()
		History(store, fakeAliaser{"peer-1": "Alice"}, fakeFileState{})(rr,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

		body := rr.Body.String()
		for _, want := range []string{
			`id="msg-` + fileID + `"`,
			"film.mkv",
			"18.00 GB",
			"the film",
			`max="100" value="50"`,
			"receiving…",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("❌ receiving file row does not contain %q:\n%s", want, body)
			}
		}
		if strings.Contains(body, `href="/file/`+fileID+`"`) {
			t.Fatalf("❌ receiving file row has a download link:\n%s", body)
		}
	})

	t.Run("ready", func(t *testing.T) {
		rr := httptest.NewRecorder()
		History(store, fakeAliaser{"peer-1": "Alice"}, fakeFileState{fileID: true})(rr,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

		body := rr.Body.String()
		for _, want := range []string{
			`href="/file/` + fileID + `"`,
			`<video controls`,
			`src="/file/` + fileID + `"`,
			`playsinline`,
			"film.mkv",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("❌ ready file row does not contain %q:\n%s", want, body)
			}
		}
		if strings.Contains(body, "receiving…") {
			t.Fatalf("❌ ready file row still shows the receiving label:\n%s", body)
		}
		if strings.Contains(body, "file-progress-"+fileID) {
			t.Fatalf("❌ ready file row still shows the progress bar:\n%s", body)
		}
	})
}

type fileProgressState struct {
	off int64
}

func (f fileProgressState) Ready(string) bool { return false }

func (f fileProgressState) Progress(string, string, []byte) int64 { return f.off }

func TestHistoryRendersOutgoingFileTransfer(t *testing.T) {
	t.Parallel()

	const fileID = "33333333-3333-4333-8333-333333333333"
	at := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.Local)
	desc, err := proto.Marshal(&protocol.GhostFileTransfer{
		Name:   "film.mkv",
		Size:   10_000_000_000,
		Mime:   "video/x-matroska",
		Sha256: make([]byte, 32),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	data, err := proto.Marshal(&protocol.GhostMessage{
		Id:        fileID,
		SenderId:  "me",
		Type:      protocol.GhostMessage_FILE,
		Text:      "the film",
		Blob:      desc,
		Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{{
		Peer:      "peer-1",
		Direction: messages.Outgoing,
		Status:    messages.Delivered,
		Timestamp: at.UnixNano(),
		Data:      data,
	}}}

	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, fileProgressState{off: 5_000_000_000})(rr,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history", nil))

	body := rr.Body.String()
	for _, want := range []string{
		`class="msg-chat is-out flex-wrap ack"`,
		`data-msg-id="` + fileID + `"`,
		`max="100" value="50"`,
		"film.mkv",
		"10.00 GB",
		"the film",
		"sending…",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("❌ outgoing file row does not contain %q:\n%s", want, body)
		}
	}
}

func historyRowAt(t *testing.T, text string, at time.Time) messages.Message {
	t.Helper()

	body, err := proto.Marshal(protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, text))
	if err != nil {
		t.Fatal("❌", err)
	}
	return messages.Message{
		Cursor:    []byte("cursor-" + text),
		Peer:      "peer-1",
		Direction: messages.Incoming,
		Timestamp: at.UnixNano(),
		Data:      body,
	}
}

func TestHistoryRendersDayRules(t *testing.T) {
	t.Parallel()

	year := time.Now().Year() - 2
	first := time.Date(year, time.January, 2, 23, 0, 0, 0, time.Local)
	second := first.AddDate(0, 0, 1)
	store := &fakeHistoryStore{items: []messages.Message{
		historyRowAt(t, "first", first),
		historyRowAt(t, "second", second),
	}}

	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(
		rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history?peer=peer-1", nil))

	body := rr.Body.String()
	if got := strings.Count(body, `class="day-sep"`); got != 2 {
		t.Fatalf("❌ rendered %d day rules, want 2:\n%s", got, body)
	}
	top := strings.Index(body, "<span>"+first.Format("Mon 02 Jan 2006")+"</span>")
	internal := strings.Index(body, "<span>"+second.Format("Mon 02 Jan 2006")+"</span>")
	if top < 0 || internal < 0 || top >= internal {
		t.Fatalf("❌ day rules are out of order (%d/%d):\n%s", top, internal, body)
	}
}

func TestHistoryRendersThePageBoundaryDayRule(t *testing.T) {
	t.Parallel()

	year := time.Now().Year()
	first := time.Date(year, time.January, 2, 23, 0, 0, 0, time.Local)
	second := first.AddDate(0, 0, 1)
	current := second.AddDate(0, 0, 1)
	store := &fakeHistoryStore{items: []messages.Message{
		historyRowAt(t, "older", first),
		historyRowAt(t, "middle", second),
	}}

	rr := httptest.NewRecorder()
	url := "/history?before=cursor-current&day=" + current.Format(time.DateOnly)
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(
		rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, url, nil))

	body := rr.Body.String()
	if got := strings.Count(body, `class="day-sep"`); got != 3 {
		t.Fatalf("❌ rendered %d day rules, want 3:\n%s", got, body)
	}
	top := strings.Index(body, "<span>"+first.Format("Mon 02 Jan")+"</span>")
	internal := strings.Index(body, "<span>"+second.Format("Mon 02 Jan")+"</span>")
	boundary := strings.Index(body, "<span>"+current.Format("Mon 02 Jan")+"</span>")
	if top < 0 || internal < 0 || boundary < 0 || (top >= internal || internal >= boundary) {
		t.Fatalf("❌ day rules are out of order (%d/%d/%d):\n%s", top, internal, boundary, body)
	}
}

func TestHistoryMoreUsesFirstRenderedRow(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.Local)
	control, err := proto.Marshal(protocol.NewTextMessage("me", protocol.GhostMessage_DELETE, "control-payload"))
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{
		{
			Cursor:    []byte("cursor-control"),
			Peer:      "peer-1",
			Direction: messages.Outgoing,
			Status:    messages.Delivered,
			Timestamp: at.UnixNano(),
			Data:      control,
		},
		historyRowAt(t, "first", at),
		historyRowAt(t, "second", at),
	}}

	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(
		rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
			"/history?peer=peer-1&at=cursor-control", nil))

	body := rr.Body.String()
	moreURL := `hx-get="/history?before=cursor-first&amp;day=` + at.Format(time.DateOnly) + `&amp;peer=peer-1"`
	if !strings.Contains(body, moreURL) {
		t.Fatalf("❌ More URL does not use the first rendered row:\n%s", body)
	}
	if strings.Contains(body, "control-payload") {
		t.Fatalf("❌ control message was rendered:\n%s", body)
	}
	if got := strings.Count(body, `class="msg-chat`); got != 2 {
		t.Fatalf("❌ rendered %d messages, want 2:\n%s", got, body)
	}
	if got := strings.Count(body, `class="day-sep"`); got != 1 {
		t.Fatalf("❌ rendered %d day rules, want 1:\n%s", got, body)
	}
}

func TestHistoryMoreWithoutRenderedRows(t *testing.T) {
	t.Parallel()

	day := time.Now().Format(time.DateOnly)
	store := &fakeHistoryStore{}
	rr := httptest.NewRecorder()
	History(store, fakeAliaser{}, nil)(
		rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
			"/history?before=cursor-current&day="+day, nil))

	body := rr.Body.String()
	if got := strings.Count(body, `class="day-sep"`); got != 1 {
		t.Fatalf("❌ rendered %d day rules, want 1:\n%s", got, body)
	}
	if strings.Contains(body, "history-head") {
		t.Fatalf("❌ an empty older page must not create history-head:\n%s", body)
	}
}

func TestHistoryMoreSameDayHasNoBoundaryRule(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.Local)
	store := &fakeHistoryStore{items: []messages.Message{
		historyRowAt(t, "older", at),
		historyRowAt(t, "middle", at),
	}}

	rr := httptest.NewRecorder()
	url := "/history?before=cursor-current&day=" + at.Format(time.DateOnly)
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(
		rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, url, nil))

	body := rr.Body.String()
	if got := strings.Count(body, `class="day-sep"`); got != 1 {
		t.Fatalf("❌ rendered %d day rules, want 1:\n%s", got, body)
	}
}

func TestHistoryMoreWithoutAnyRenderableRow(t *testing.T) {
	t.Parallel()

	control, err := proto.Marshal(protocol.NewTextMessage("me", protocol.GhostMessage_DELETE, "control-payload"))
	if err != nil {
		t.Fatal("❌", err)
	}
	items := make([]messages.Message, 0, historyLimit+1)
	for i := range historyLimit + 1 {
		items = append(items, messages.Message{
			Cursor:    []byte("cursor-" + string(rune('a'+i))),
			Peer:      "peer-1",
			Direction: messages.Outgoing,
			Status:    messages.Delivered,
			Timestamp: time.Now().UnixNano(),
			Data:      control,
		})
	}
	store := &fakeHistoryStore{items: items}

	rr := httptest.NewRecorder()
	History(store, fakeAliaser{"peer-1": "Alice"}, nil)(
		rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history?peer=peer-1", nil))

	body := rr.Body.String()
	if !strings.Contains(body, "history-more") {
		t.Fatalf("❌ an all-control page lost the More button:\n%s", body)
	}
	if got := strings.Count(body, `class="day-sep"`); got != 0 {
		t.Fatalf("❌ rendered %d day rules, want 0:\n%s", got, body)
	}
	moreURL := `hx-get="/history?before=cursor-b&amp;peer=peer-1"`
	if !strings.Contains(body, moreURL) {
		t.Fatalf("❌ More URL does not use the oldest visible cursor:\n%s", body)
	}
}

func TestHistoryUpdatesRendersOnlyNewRows(t *testing.T) {
	t.Parallel()

	data, err := proto.Marshal(protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "synced"))
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{{
		Peer:      "peer-1",
		Timestamp: time.Now().UnixNano(),
		Data:      data,
	}}}
	rr := httptest.NewRecorder()
	HistoryUpdates(store, fakeAliaser{"peer-1": "Alice"}, nil)(
		rr,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet,
			"/history/updates?peer=peer-1&after=id-1", nil),
	)
	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200", rr.Code)
	}
	if store.peer != "peer-1" || string(store.before) != "id-1" || store.limit != historyUpdatesLimit {
		t.Fatalf("❌ query = peer=%q after=%q limit=%d", store.peer, store.before, store.limit)
	}
	if !strings.Contains(rr.Body.String(), "synced") {
		t.Fatalf("❌ updates body has no message: %s", rr.Body.String())
	}

	rr = httptest.NewRecorder()
	HistoryUpdates(store, fakeAliaser{}, nil)(
		rr,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/history/updates?peer=peer-1", nil),
	)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status without after = %d, want 204", rr.Code)
	}
}

func TestHistoryUpdatesPatchesVisibleRows(t *testing.T) {
	t.Parallel()

	msg := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "acked")
	msg.Id = "id-1"
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{{
		Peer:      "peer-1",
		Timestamp: time.Now().UnixNano(),
		Direction: messages.Outgoing,
		Status:    messages.Delivered,
		Data:      data,
	}}}
	rr := httptest.NewRecorder()
	HistoryUpdates(store, fakeAliaser{"peer-1": "Alice"}, nil)(
		rr,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet,
			"/history/updates?peer=peer-1&after=missing&ids=id-1", nil),
	)
	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, `hx-swap-oob="outerHTML"`) || !strings.Contains(body, `msg-chat is-out ack`) {
		t.Fatalf("❌ patched row has no OOB ack state: %s", body)
	}
}

func TestHistoryUpdatesSkipsExistingDayRule(t *testing.T) {
	t.Parallel()

	at := time.Now()
	data, err := proto.Marshal(protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "same-day"))
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &fakeHistoryStore{items: []messages.Message{{
		Peer:      "peer-1",
		Timestamp: at.UnixNano(),
		Data:      data,
	}}}
	rr := httptest.NewRecorder()
	HistoryUpdates(store, fakeAliaser{"peer-1": "Alice"}, nil)(
		rr,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet,
			"/history/updates?peer=peer-1&after=id-1&day="+url.QueryEscape(time.Now().Format(time.DateOnly)), nil),
	)
	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200", rr.Code)
	}
	if strings.Contains(rr.Body.String(), `class="day-sep"`) {
		t.Fatalf("❌ duplicate day rule in updates: %s", rr.Body.String())
	}
}
