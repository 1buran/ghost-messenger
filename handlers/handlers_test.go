package handlers

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
	"github.com/1buran/ghost-messenger/ui"
)

// captureModel records every message the dispatcher delivers to it.
type captureModel struct {
	got chan core.Msg
}

func (m *captureModel) Update(msg core.Msg) core.Effect {
	select {
	case m.got <- msg:
	default:
	}
	return nil
}

func newCaptureDispatcher(t *testing.T) (*core.Dispatcher, *captureModel) {
	t.Helper()

	capture := &captureModel{got: make(chan core.Msg, 1)}
	d := core.NewDispatcher()
	d.RegisterConsumer(capture)
	go d.Run(t.Context())
	return d, capture
}

func waitCapture(t *testing.T, ch chan core.Msg) core.Msg {
	t.Helper()

	select {
	case msg := <-ch:
		return msg
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the dispatched message")
		return nil
	}
}

type savedContacts map[types.GhostID]bool

func (f savedContacts) Saved(id types.GhostID) bool { return f[id] }

func TestBotFrame(t *testing.T) {
	t.Parallel()

	start := botFrame("/start", "/start")
	if start == nil || start.GetType() != protocol.GhostBot_START {
		t.Fatalf("❌ start frame = %+v, want START", start)
	}
	stop := botFrame("/stop", "/stop")
	if stop == nil || stop.GetType() != protocol.GhostBot_STOP {
		t.Fatalf("❌ stop frame = %+v, want STOP", stop)
	}
	subscribe := botFrame("/subscribe", "/subscribe one  two")
	if subscribe == nil || subscribe.GetType() != protocol.GhostBot_SUBSCRIBE {
		t.Fatalf("❌ subscribe frame = %+v, want SUBSCRIBE", subscribe)
	}
	if !slices.Equal(subscribe.GetTopics(), []string{"one", "two"}) {
		t.Fatalf("❌ subscribe topics = %v, want [one two]", subscribe.GetTopics())
	}

	for cmd, want := range map[string]protocol.GhostBot_Type{
		"/subscriptions": protocol.GhostBot_SUBSCRIPTIONS,
		"/help":          protocol.GhostBot_HELP,
		"/update":        protocol.GhostBot_UPDATE,
	} {
		frame := botFrame(cmd, cmd)
		if frame == nil || frame.GetType() != want {
			t.Fatalf("❌ %s frame = %+v, want %s", cmd, frame, want)
		}
	}

	custom := botFrame("/ping", "/ping one  two")
	if custom == nil || custom.GetType() != protocol.GhostBot_CUSTOM {
		t.Fatalf("❌ custom frame = %+v, want CUSTOM", custom)
	}
	if got := custom.GetCommand(); got.GetName() != "/ping" ||
		!slices.Equal(got.GetArgs(), []string{"one", "two"}) {
		t.Fatalf("❌ custom command = %+v, want /ping [one two]", got)
	}

	for _, cmd := range []string{"", "start", "START"} {
		if frame := botFrame(cmd, "/start"); frame != nil {
			t.Fatalf("❌ botFrame(%q) = %+v, want nil: the endpoint expects /cmd", cmd, frame)
		}
	}
}

func TestSendDispatchesOutgoingText(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/send?msgText=hello&targetID=peer-1", nil)
	rr := httptest.NewRecorder()
	Send(d, savedContacts{"peer-1": true})(rr, req)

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

func TestSendIgnoresBotCommand(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send?targetID=peer-1&botCommand=%2Fstart&msgText=%2Fstart",
		nil,
	)
	rr := httptest.NewRecorder()
	Send(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingText)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingText", msg)
	}
	if msg.To != "peer-1" || msg.Text != "/start" {
		t.Fatalf("❌ OutgoingText = %+v, want (peer-1, /start)", msg)
	}
}

func TestSendDispatchesQuickForward(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)

	const forwardID = "123e4567-e89b-12d3-a456-426614174000"
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send?forwardID="+forwardID+"&msgText=comment&targetID=peer-1",
		nil,
	)
	rr := httptest.NewRecorder()
	Send(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingQuickForward)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingQuickForward", msg)
	}
	if msg.MsgID != forwardID || msg.To != "peer-1" || msg.Text != "comment" {
		t.Fatalf("❌ OutgoingQuickForward = %+v, want (%s, peer-1, comment)", msg, forwardID)
	}
}

func TestSendRejectsInvalidForward(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/send?forwardID=bad&msgText=comment&targetID=peer-1",
		nil,
	)
	rr := httptest.NewRecorder()
	Send(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestSendRejectsGet(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/send?msgText=hello&targetID=peer-1", nil)
	rr := httptest.NewRecorder()
	Send(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestSendRejectsUnknownContact(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/send?msgText=hello&targetID=unknown", nil)
	rr := httptest.NewRecorder()
	Send(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestSendImageDispatchesOutgoingImage(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	file, err := mw.CreateFormFile("file", "pic.png")
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := file.Write([]byte{1, 2, 3}); err != nil {
		t.Fatal("❌", err)
	}
	if err := mw.WriteField("targetID", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := mw.WriteField("caption", "pic"); err != nil {
		t.Fatal("❌", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal("❌", err)
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/send-image", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	SendImage(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingImage)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingImage", msg)
	}
	if msg.To != "peer-1" || msg.Title != "pic" || !bytes.Equal(msg.Data, []byte{1, 2, 3}) {
		t.Fatalf("❌ OutgoingImage = %+v, want (peer-1, pic, [1 2 3])", msg)
	}
}

func TestSendImageRejectsOversizedUpload(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	file, err := mw.CreateFormFile("file", "large.png")
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := file.Write(bytes.Repeat([]byte{1}, maxImageBody+1)); err != nil {
		t.Fatal("❌", err)
	}
	if err := mw.WriteField("targetID", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal("❌", err)
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/send-image", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	SendImage(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusRequestEntityTooLarge)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestReactDispatchesReaction(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174001"},
		"targetID":  {"peer-1"},
		"code":      {"heart"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/react", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	React(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingReaction)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingReaction", msg)
	}
	if msg.To != "peer-1" || msg.MsgID != form.Get("messageID") || msg.Code != "heart" {
		t.Fatalf("❌ OutgoingReaction = %+v, want (peer-1, %q, heart)", msg, form.Get("messageID"))
	}
}

func TestReactToggleDispatchesToggle(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174001"},
		"targetID":  {"peer-1"},
		"code":      {"heart"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/react/toggle", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	ReactToggle(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingReaction)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingReaction", msg)
	}
	if !msg.Toggle || msg.To != "peer-1" || msg.MsgID != form.Get("messageID") || msg.Code != "heart" {
		t.Fatalf("❌ OutgoingReaction = %+v, want (peer-1, %q, heart, toggle)", msg, form.Get("messageID"))
	}
}

func TestDeleteDispatchesOutgoingDelete(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174001"},
		"targetID":  {"peer-1"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	Delete(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingDelete)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingDelete", msg)
	}
	if msg.To != "peer-1" || msg.MsgID != form.Get("messageID") {
		t.Fatalf("❌ OutgoingDelete = %+v, want (peer-1, %q)", msg, form.Get("messageID"))
	}
}

func TestDeleteRejectsInvalidMessage(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/delete?messageID=bad&targetID=peer-1", nil)
	rr := httptest.NewRecorder()
	Delete(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestEditDispatchesOutgoingEdit(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174001"},
		"targetID":  {"peer-1"},
		"msgText":   {"fixed"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/edit", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	Edit(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingEdit)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingEdit", msg)
	}
	if msg.To != "peer-1" || msg.MsgID != form.Get("messageID") ||
		msg.Payload.GetType() != protocol.GhostMessage_TEXT || msg.Payload.GetText() != "fixed" {
		t.Fatalf("❌ OutgoingEdit = %+v, want (peer-1, %q, fixed)", msg, form.Get("messageID"))
	}
}

func TestEditRejectsBlankText(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174001"},
		"targetID":  {"peer-1"},
		"msgText":   {"   "},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/edit", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	Edit(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestReactRejectsInvalidCode(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174001"},
		"targetID":  {"peer-1"},
		"code":      {"❤️"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/react", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	React(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestReactRejectsUnknownContact(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174001"},
		"targetID":  {"unknown"},
		"code":      {"heart"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/react", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	React(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestSendImageRejectsUnknownContact(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	file, err := mw.CreateFormFile("file", "pic.png")
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := file.Write([]byte{1, 2, 3}); err != nil {
		t.Fatal("❌", err)
	}
	if err := mw.WriteField("targetID", "unknown"); err != nil {
		t.Fatal("❌", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal("❌", err)
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/send-image", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	SendImage(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestSendImageRejectsRequestWithoutFile(t *testing.T) {
	t.Parallel()

	d, _ := newCaptureDispatcher(t)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/send-image?targetID=peer-1", nil)
	rr := httptest.NewRecorder()
	SendImage(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

type aliasTestRoster struct {
	setID   types.GhostID
	setName string
}

func (f *aliasTestRoster) SetAlias(id types.GhostID, alias string) {
	f.setID, f.setName = id, alias
}
func (f *aliasTestRoster) Alias(types.GhostID) string                  { return f.setName }
func (f *aliasTestRoster) Add(types.GhostID, types.PeerID, bool) error { return nil }
func (f *aliasTestRoster) Saved(types.GhostID) bool                    { return true }
func (f *aliasTestRoster) ID(types.PeerID) types.GhostID               { return "ghost-1" }

type fakePendingMeets struct {
	id    types.GhostID
	alias string
	ok    bool
}

func (f fakePendingMeets) NextIncoming() (types.GhostID, string, bool) {
	return f.id, f.alias, f.ok
}

type aliasTestNetwork struct{}

func (f *aliasTestNetwork) ConnectedPeers() (peers, bots []types.PeerID) {
	return []types.PeerID{"peer-1"}, nil
}

type aliasTestChat struct {
	meetAlias string
	meetTo    types.GhostID
}

func (f *aliasTestChat) SendMeetRequest(alias string, to types.GhostID) {
	f.meetAlias, f.meetTo = alias, to
}

func (f *aliasTestChat) SendMeetAccept(alias string, to types.GhostID) {
	f.meetAlias, f.meetTo = alias, to
}

func (f *aliasTestChat) SendMeetDecline(alias string, to types.GhostID) {
	f.meetAlias, f.meetTo = alias, to
}

func (f *aliasTestChat) SendMeetUpdate(alias string, to types.GhostID) {
	f.meetAlias, f.meetTo = alias, to
}

func TestAliasSetsAndBroadcastsValidAlias(t *testing.T) {
	t.Parallel()

	roster := &aliasTestRoster{}
	chat := &aliasTestChat{}
	ident := identity.NewService(roster, &aliasTestNetwork{}, chat, "me")

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/set-alias?myAlias=Alice", nil)
	rr := httptest.NewRecorder()
	Alias(ident, domain.ValidateAlias)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if roster.setID != "me" || roster.setName != "Alice" {
		t.Fatalf("❌ SetAlias(%q, %q), want (me, Alice)", roster.setID, roster.setName)
	}
	if chat.meetAlias != "Alice" {
		t.Fatalf("❌ meet update(%q), want Alice", chat.meetAlias)
	}
}

func TestAliasRejectsInvalidAlias(t *testing.T) {
	t.Parallel()

	roster := &aliasTestRoster{}
	ident := identity.NewService(roster, &aliasTestNetwork{}, &aliasTestChat{}, "me")

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/set-alias?myAlias=abcd", nil)
	rr := httptest.NewRecorder()
	Alias(ident, domain.ValidateAlias)(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	if roster.setName != "" {
		t.Fatalf("❌ SetAlias was called with %q, want no calls", roster.setName)
	}
}

func TestAliasRejectsGet(t *testing.T) {
	t.Parallel()

	roster := &aliasTestRoster{}
	ident := identity.NewService(roster, &aliasTestNetwork{}, &aliasTestChat{}, "me")

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/set-alias?myAlias=Alice", nil)
	rr := httptest.NewRecorder()
	Alias(ident, domain.ValidateAlias)(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
	if roster.setName != "" {
		t.Fatalf("❌ SetAlias was called with %q, want no calls", roster.setName)
	}
}

func TestPing(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ping", nil)
	rr := httptest.NewRecorder()
	Ping(rr, req)

	if !strings.Contains(rr.Body.String(), "Pong") {
		t.Fatalf("❌ Ping body = %q, want it to contain Pong", rr.Body.String())
	}
}

func TestRootRendersRevokedScreen(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), nil, nil, func() bool { return true }, false)(rr, req)

	if rr.Code != http.StatusGone {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusGone)
	}
	if !strings.Contains(rr.Body.String(), "Device revoked") {
		t.Fatalf("❌ revoked body = %q", rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `href="/static/dist/ghost.css"`) {
		t.Fatal("❌ revoked screen does not load the client stylesheet")
	}
	if strings.Contains(rr.Body.String(), `id="tab-contacts"`) {
		t.Fatal("❌ revoked device rendered the normal client")
	}
}

func TestRootRendersLayout(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), nil, nil, nil, false)(rr, req)

	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("❌ Content-Type = %q, want text/html", ct)
	}
	for _, want := range []string{"Alice", `id="tab-contacts"`, `id="tab-nearby"`, `id="tab-pending"`, "Pending Meets", `id="msg-menu"`, `id="msg-edit-park"`, `id="msg-edit-form"`, `id="emoji-picker"`, `id="quick-picker"`, `id="settings-quick"`, `id="pairing-form"`, `hx-post="/settings/pairing"`, `x-ref="pairingLink"`, `x-model="pairLink"`, `class="gi gi-monitor-smartphone`, `sse-swap="Paired,PairFailed"`, `id="settings-devices"`, `hx-get="/settings/devices"`, `hx-trigger="load, sse:Paired, sse:Devices, Devices from:body"`, `id="settings-network"`, `hx-post="/settings/network"`, "IPv6 Enabled", "NATPortMap (UPnP/NAT-PMP)", "Port range", `name="port_start"`, `name="port_count"`, "Relay", `name="relay"`, "Save", `Sync-Messages`, `hx-post="/react"`, `hx-post="/settings/quick"`, `openQuickPicker(0)`, `name="code"`, "👍", "❤️", `hx-get="/search"`, `hx-indicator=".search-spinner, #chat-history"`, "search-spinner", `class="gi gi-chevrons-right`, "main-nav", "search-open", `src="/static/dist/sdk.js"`} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ Root body does not contain %q: %s", want, rr.Body.String())
		}
	}
	for _, unwanted := range []string{`:disabled="!pairLink.trim()"`, `:disabled="!invite.trim()"`} {
		if strings.Contains(rr.Body.String(), unwanted) {
			t.Fatalf("❌ action buttons must stay enabled, found %q", unwanted)
		}
	}
	if got := strings.Count(rr.Body.String(), `hx-post="/edit"`); got != 1 {
		t.Fatalf("❌ rendered %d edit forms, want one shared editor", got)
	}
	if strings.Contains(rr.Body.String(), `aria-label="Close menu"`) {
		t.Fatal("❌ the message menu must close by tapping its row again, not by a close button")
	}

	wantButtons := 2 * len(domain.QuickReactions)
	for _, group := range domain.ReactionGroups {
		wantButtons += len(group.Items)
	}
	for _, group := range domain.QuickPaletteGroups() {
		wantButtons += len(group.Items)
	}
	if got := strings.Count(rr.Body.String(), `name="code"`); got != wantButtons {
		t.Fatalf("❌ rendered %d reaction buttons, want %d", got, wantButtons)
	}
}

func TestRootRendersDesktopBridgeOnlyWhenCanQuit(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	canQuit := httptest.NewRecorder()
	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), nil, nil, nil, true)(canQuit, req)
	for _, want := range []string{"window.GhostDesktop", `id="ghost-desktop-quit"`, `hx-post="/host/quit"`, `hx-swap="none"`} {
		if !strings.Contains(canQuit.Body.String(), want) {
			t.Fatalf("❌ quit-enabled Root body does not contain %q", want)
		}
	}

	plain := httptest.NewRecorder()
	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), nil, nil, nil, false)(plain, req)
	if strings.Contains(plain.Body.String(), "window.GhostDesktop") {
		t.Fatal("❌ plain Root body rendered the desktop bridge")
	}
	if strings.Contains(plain.Body.String(), `id="ghost-desktop-quit"`) {
		t.Fatal("❌ plain Root body rendered the desktop quit request")
	}
}

// A request stored before a restart is rendered with the page: the SSE stream
// carries changes, not the state, so it would otherwise never be shown again.
func TestRootReplaysAPendingMeetRequest(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	meets := fakePendingMeets{
		id:    "AbCdEf12345",
		alias: "Alice",
		ok:    true,
	}
	Root("me", fakeAliaser{"me": "Me"}, meets, newFakeQuickReactions(), nil, nil, nil, false)(rr, req)

	for _, want := range []string{
		"ghost-AbCdEf12345",
		"Alice",
		`hx-post="/meet/accept"`,
		`hx-vals='{"id":"AbCdEf12345"}'`,
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ Root body does not contain %q: %s", want, rr.Body.String())
		}
	}
}

type fakeInfoNotifier struct {
	got chan string
}

func (f *fakeInfoNotifier) NotifyInfo(text string) {
	if f.got != nil {
		f.got <- text
	}
}

func TestEventsRejectsSecondClient(t *testing.T) {
	// Serial: the test mutates the package-level eventsActive gate.
	eventsActive.Store(true)
	t.Cleanup(func() { eventsActive.Store(false) })

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/events", nil)
	rr := httptest.NewRecorder()
	Events(&fakeInfoNotifier{}, false)(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusConflict)
	}
}

func TestForwardDispatchesSelectedMessages(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174000", "123e4567-e89b-12d3-a456-426614174001"},
		"targetID":  {"peer-1", "peer-2", "peer-1"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/forward", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	Forward(d, savedContacts{"peer-1": true, "peer-2": true})(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}

	msg, ok := waitCapture(t, capture.got).(messages.OutgoingForward)
	if !ok {
		t.Fatalf("❌ dispatched message = %T, want messages.OutgoingForward", msg)
	}
	if len(msg.IDs) != 2 || msg.IDs[1] != "123e4567-e89b-12d3-a456-426614174001" {
		t.Fatalf("❌ IDs = %v, want both selected messages", msg.IDs)
	}
	if len(msg.To) != 2 || msg.To[0] != "peer-1" || msg.To[1] != "peer-2" {
		t.Fatalf("❌ targets = %v, want [peer-1 peer-2] without duplicates", msg.To)
	}
}

func TestForwardRejectsEmptySelection(t *testing.T) {
	t.Parallel()

	d, _ := newCaptureDispatcher(t)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/forward", strings.NewReader("messageID=not-a-uuid"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	Forward(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestForwardRejectsUnknownContact(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	form := url.Values{
		"messageID": {"123e4567-e89b-12d3-a456-426614174000"},
		"targetID":  {"unknown"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/forward", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	Forward(d, savedContacts{"peer-1": true})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	select {
	case msg := <-capture.got:
		t.Fatalf("❌ dispatched message = %T, want none", msg)
	default:
	}
}

func TestEventsSetsHeadersAndNotifies(t *testing.T) {
	// Serial: the test mutates the package-level eventsActive gate.
	eventsActive.Store(false)
	t.Cleanup(func() { eventsActive.Store(false) })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	notifier := &fakeInfoNotifier{got: make(chan string, 1)}
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/events", nil)
	rr := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		Events(notifier, false)(rr, req)
		close(done)
	}()

	select {
	case text := <-notifier.got:
		if !strings.Contains(text, "online") {
			t.Fatalf("❌ NotifyInfo(%q), want it to mention online", text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for NotifyInfo")
	}

	if ct := rr.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("❌ Content-Type = %q, want text/event-stream", ct)
	}
	if acao := rr.Header().Get("Access-Control-Allow-Origin"); acao != "" {
		t.Fatalf("❌ Access-Control-Allow-Origin = %q, want none", acao)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("❌ Events handler did not stop after the request context was cancelled")
	}
}

type contactsHTML []byte

func (c contactsHTML) Contacts() []byte { return c }

func TestContactsRefreshesNearby(t *testing.T) {
	t.Parallel()

	d, capture := newCaptureDispatcher(t)
	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/roster/contacts", nil)

	Contacts(contactsHTML("rows"), d)(rr, req)

	if rr.Code != http.StatusOK || rr.Body.String() != "rows" {
		t.Fatalf("❌ response = %d %q, want 200 rows", rr.Code, rr.Body.String())
	}
	msg := waitCapture(t, capture.got)
	if _, ok := msg.(ui.NearbyInvalidate); !ok {
		t.Fatalf("❌ dispatched message = %T, want ui.NearbyInvalidate", msg)
	}
}

type pendingHTML []byte

func (p pendingHTML) Pending() []byte { return p }

func TestPendingMeetsServesRows(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/roster/pending", nil)

	PendingMeets(pendingHTML("rows"))(rr, req)

	if rr.Code != http.StatusOK || rr.Body.String() != "rows" {
		t.Fatalf("❌ response = %d %q, want 200 rows", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("❌ content type = %q, want html", got)
	}
}
