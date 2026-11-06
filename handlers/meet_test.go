package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/handshake"
	"github.com/1buran/ghost-messenger/types"
)

type fakeMeetAnswerer struct {
	accepted     []types.GhostID
	declined     []types.GhostID
	err          error
	pendingID    types.GhostID
	pendingAlias string
	hasPending   bool
}

func (f *fakeMeetAnswerer) AcceptIncoming(id types.GhostID) error {
	f.accepted = append(f.accepted, id)
	return f.err
}

func (f *fakeMeetAnswerer) DeclineIncoming(id types.GhostID) error {
	f.declined = append(f.declined, id)
	return f.err
}

func (f *fakeMeetAnswerer) NextIncoming() (types.GhostID, string, bool) {
	return f.pendingID, f.pendingAlias, f.hasPending
}

func newMeetRequest(t *testing.T, path string, form url.Values) *http.Request {
	t.Helper()

	req := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestRequestMeet(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	meet := &fakeMeetRequester{}
	rr := httptest.NewRecorder()

	RequestMeet(meet, core.NewDispatcher())(rr, newMeetRequest(t, "/meet", url.Values{"node": {string(peer)}}))

	if rr.Code != http.StatusAccepted {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusAccepted, rr.Body.String())
	}
	if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("❌ content type = %q, want html", got)
	}
	if !strings.Contains(rr.Body.String(), "Meet request sent") {
		t.Fatalf("❌ body = %q, want the queued-request message", rr.Body.String())
	}
	if len(meet.sent) != 1 || meet.sent[0] != peer {
		t.Fatalf("❌ meet requests = %v, want [%s]", meet.sent, peer)
	}
}

func TestRequestMeetRejectsInvalidPeer(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	RequestMeet(&fakeMeetRequester{}, core.NewDispatcher())(rr, newMeetRequest(t, "/meet", url.Values{"node": {"not-a-peer"}}))

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestRequestMeetFailure(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	meet := &fakeMeetRequester{err: errors.New("storage failed")}
	rr := httptest.NewRecorder()

	RequestMeet(meet, core.NewDispatcher())(rr, newMeetRequest(t, "/meet", url.Values{"node": {string(peer)}}))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}

func TestAcceptMeet(t *testing.T) {
	t.Parallel()

	meet := &fakeMeetAnswerer{}
	id := types.GhostID("AbCdEf12345")
	rr := httptest.NewRecorder()

	AcceptMeet(meet)(rr, newMeetRequest(t, "/meet/accept", url.Values{"id": {string(id)}}))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if got := rr.Header().Get("HX-Trigger"); got != meetsChanged {
		t.Fatalf("❌ HX-Trigger = %q, want %q", got, meetsChanged)
	}
	if len(meet.accepted) != 1 || meet.accepted[0] != id {
		t.Fatalf("❌ accepted = %v, want [%s]", meet.accepted, id)
	}
}

func TestAcceptMeetWithoutAPendingRequest(t *testing.T) {
	t.Parallel()

	meet := &fakeMeetAnswerer{err: handshake.ErrNoMeetRequest}
	rr := httptest.NewRecorder()

	AcceptMeet(meet)(rr, newMeetRequest(t, "/meet/accept", url.Values{"id": {"AbCdEf12345"}}))

	if rr.Code != http.StatusNotFound {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestAcceptMeetFailure(t *testing.T) {
	t.Parallel()

	meet := &fakeMeetAnswerer{err: errors.New("storage failed")}
	rr := httptest.NewRecorder()

	AcceptMeet(meet)(rr, newMeetRequest(t, "/meet/accept", url.Values{"id": {"AbCdEf12345"}}))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}

func TestDeclineMeet(t *testing.T) {
	t.Parallel()

	meet := &fakeMeetAnswerer{}
	id := types.GhostID("AbCdEf12345")
	rr := httptest.NewRecorder()

	DeclineMeet(meet)(rr, newMeetRequest(t, "/meet/decline", url.Values{"id": {string(id)}}))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if got := rr.Header().Get("HX-Trigger"); got != pendingMeetsChanged {
		t.Fatalf("❌ HX-Trigger = %q, want %q", got, pendingMeetsChanged)
	}
	if len(meet.declined) != 1 || meet.declined[0] != id {
		t.Fatalf("❌ declined = %v, want [%s]", meet.declined, id)
	}
}

func TestMeetHandlersRejectMissingID(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	AcceptMeet(&fakeMeetAnswerer{})(rr, newMeetRequest(t, "/meet/accept", url.Values{}))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ accept status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// After an answer the response carries the next pending prompt, so the client
// does not have to guess whether the queue is empty.
func TestAcceptMeetReturnsTheNextPrompt(t *testing.T) {
	t.Parallel()

	meet := &fakeMeetAnswerer{
		pendingID:    "Next1234567",
		pendingAlias: "Bob",
		hasPending:   true,
	}
	rr := httptest.NewRecorder()

	AcceptMeet(meet)(rr, newMeetRequest(t, "/meet/accept", url.Values{"id": {"AbCdEf12345"}}))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	for _, want := range []string{
		"ghost-Next1234567",
		"Bob",
		`hx-post="/meet/accept"`,
		`hx-vals='{"id":"Next1234567"}'`,
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body = %s, want it to contain %q", rr.Body.String(), want)
		}
	}
}
