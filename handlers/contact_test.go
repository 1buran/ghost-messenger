package handlers

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/types"
)

type fakeContactRoster struct {
	id      types.GhostID
	saved   map[types.GhostID]bool
	aliases map[types.GhostID]string
	added   []types.PeerID
	set     map[types.GhostID]string
	pins    map[types.GhostID][]byte
}

func (f *fakeContactRoster) Add(id types.GhostID, peer types.PeerID, _ bool) error {
	f.added = append(f.added, peer)
	f.saved[id] = true
	return nil
}

func (f *fakeContactRoster) Alias(id types.GhostID) string { return f.aliases[id] }

func (f *fakeContactRoster) ID(types.PeerID) types.GhostID { return f.id }

func (f *fakeContactRoster) Saved(id types.GhostID) bool { return f.saved[id] }

func (f *fakeContactRoster) PinAccount(id types.GhostID, pub []byte) error {
	if f.pins == nil {
		f.pins = map[types.GhostID][]byte{}
	}
	f.pins[id] = append([]byte(nil), pub...)
	return nil
}

type fakeMeetRequester struct {
	sent []types.PeerID
	err  error
}

func (f *fakeMeetRequester) Request(node types.PeerID) error {
	f.sent = append(f.sent, node)
	return f.err
}

func (f *fakeContactRoster) SetAlias(id types.GhostID, alias string) {
	f.set[id] = alias
	f.aliases[id] = alias
}

func newContactRequest(t *testing.T, link string) *http.Request {
	t.Helper()

	form := url.Values{"link": {link}}
	req := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, "/contact", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestAddContact(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	roster := &fakeContactRoster{
		id:      "AbCdEf12345",
		saved:   map[types.GhostID]bool{},
		aliases: map[types.GhostID]string{},
		set:     map[types.GhostID]string{},
	}

	meet := &fakeMeetRequester{}
	rr := httptest.NewRecorder()
	AddContact(roster, meet, "own")(rr, newContactRequest(t, identity.Invite(peer, "Alice")))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "Contact added") {
		t.Fatalf("❌ body = %q, want the contact-added notice", rr.Body.String())
	}
	if got := rr.Header().Get("HX-Trigger"); got != "contactsChanged" {
		t.Fatalf("❌ HX-Trigger = %q, want contactsChanged", got)
	}
	if len(roster.added) != 1 || roster.added[0] != peer {
		t.Fatalf("❌ added = %v, want [%s]", roster.added, peer)
	}
	if got := roster.set[roster.id]; got != "Alice" {
		t.Fatalf("❌ alias = %q, want Alice", got)
	}
	if len(meet.sent) != 1 || meet.sent[0] != peer {
		t.Fatalf("❌ meet requests = %v, want [%s]", meet.sent, peer)
	}
}

func TestAddAccountContact(t *testing.T) {
	t.Parallel()

	accountPub, accountID := newAccount(t)
	peer := newPeerID(t)
	roster := &fakeContactRoster{
		id:      "AbCdEf12345",
		saved:   map[types.GhostID]bool{},
		aliases: map[types.GhostID]string{},
		set:     map[types.GhostID]string{},
	}
	meet := &fakeMeetRequester{}
	rr := httptest.NewRecorder()
	AddContact(roster, meet, "own")(
		rr, newContactRequest(t, identity.AccountInvite(accountID, accountPub, peer, "Alice")),
	)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if len(roster.added) != 1 || roster.added[0] != peer {
		t.Fatalf("❌ added = %v, want [%s]", roster.added, peer)
	}
	if !bytes.Equal(roster.pins[accountID], accountPub) {
		t.Fatalf("❌ pinned account key = %x, want %x", roster.pins[accountID], accountPub)
	}
	if got := roster.set[accountID]; got != "Alice" {
		t.Fatalf("❌ alias = %q, want Alice", got)
	}
	if len(meet.sent) != 1 || meet.sent[0] != peer {
		t.Fatalf("❌ meet requests = %v, want [%s]", meet.sent, peer)
	}
}

func TestAddContactBarePeer(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	roster := &fakeContactRoster{
		id:      "AbCdEf12345",
		saved:   map[types.GhostID]bool{},
		aliases: map[types.GhostID]string{},
		set:     map[types.GhostID]string{},
	}

	rr := httptest.NewRecorder()
	AddContact(roster, &fakeMeetRequester{}, "own")(rr, newContactRequest(t, string(peer)))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if len(roster.added) != 1 || roster.added[0] != peer {
		t.Fatalf("❌ added = %v, want [%s]", roster.added, peer)
	}
	if len(roster.set) != 0 {
		t.Fatalf("❌ SetAlias calls = %v, want none", roster.set)
	}
}

func TestAddContactRejectsSelf(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	roster := &fakeContactRoster{
		id:      "AbCdEf12345",
		saved:   map[types.GhostID]bool{},
		aliases: map[types.GhostID]string{},
		set:     map[types.GhostID]string{},
	}

	rr := httptest.NewRecorder()
	AddContact(roster, &fakeMeetRequester{}, roster.id)(rr, newContactRequest(t, string(peer)))

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ added = %v, want no calls", roster.added)
	}
}

func TestAddContactRejectsInvalidLink(t *testing.T) {
	t.Parallel()

	roster := &fakeContactRoster{
		id:      "AbCdEf12345",
		saved:   map[types.GhostID]bool{},
		aliases: map[types.GhostID]string{},
		set:     map[types.GhostID]string{},
	}

	rr := httptest.NewRecorder()
	AddContact(roster, &fakeMeetRequester{}, "own")(rr, newContactRequest(t, "not a link"))

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	for _, want := range []string{
		"invalid invite link: expected a ghost://add link or a peer id",
		`class="input-error"`,
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body = %q, want it to contain %q", rr.Body.String(), want)
		}
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ added = %v, want no calls", roster.added)
	}
}

func TestAddContactKeepsExistingName(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	roster := &fakeContactRoster{
		id:      "AbCdEf12345",
		saved:   map[types.GhostID]bool{"AbCdEf12345": true},
		aliases: map[types.GhostID]string{"AbCdEf12345": "Bob"},
		set:     map[types.GhostID]string{},
	}

	meet := &fakeMeetRequester{}
	rr := httptest.NewRecorder()
	AddContact(roster, meet, "own")(rr, newContactRequest(t, identity.Invite(peer, "Alice")))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ added = %v, want no calls", roster.added)
	}
	if len(roster.set) != 0 {
		t.Fatalf("❌ SetAlias calls = %v, want none", roster.set)
	}
	if len(meet.sent) != 0 {
		t.Fatalf("❌ meet requests = %v, want none for an existing contact", meet.sent)
	}
}

func TestAddContactNamesPlaceholder(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	id := types.GhostID("AbCdEf12345")
	roster := &fakeContactRoster{
		id:      id,
		saved:   map[types.GhostID]bool{id: true},
		aliases: map[types.GhostID]string{id: "ghost-" + string(id)},
		set:     map[types.GhostID]string{},
	}

	rr := httptest.NewRecorder()
	AddContact(roster, &fakeMeetRequester{}, "own")(rr, newContactRequest(t, identity.Invite(peer, "Alice")))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if got := roster.set[id]; got != "Alice" {
		t.Fatalf("❌ alias = %q, want Alice", got)
	}
}

type fakeContactRemover struct {
	deleted []types.GhostID
	bot     bool
	err     error
}

func (f *fakeContactRemover) Bot(types.GhostID) bool { return f.bot }

func (f *fakeContactRemover) Delete(id types.GhostID) error {
	f.deleted = append(f.deleted, id)
	return f.err
}

type fakeRmbotStager struct {
	staged []types.GhostID
	err    error
}

func (f *fakeRmbotStager) Stage(id types.GhostID) error {
	f.staged = append(f.staged, id)
	return f.err
}

func newRemoveRequest(target string) *http.Request {
	return httptest.NewRequestWithContext(context.Background(), http.MethodDelete, target, nil)
}

func TestRemoveContact(t *testing.T) {
	t.Parallel()

	id := types.GhostID("AbCdEf12345")
	roster := &fakeContactRemover{}

	rr := httptest.NewRecorder()
	RemoveContact(roster, &fakeRmbotStager{}, core.NewDispatcher())(rr, newRemoveRequest("/contact?id="+string(id)))

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusNoContent, rr.Body.String())
	}
	if got := rr.Header().Get("HX-Trigger"); got != "contactsChanged" {
		t.Fatalf("❌ HX-Trigger = %q, want contactsChanged", got)
	}
	if len(roster.deleted) != 1 || roster.deleted[0] != id {
		t.Fatalf("❌ deleted = %v, want [%s]", roster.deleted, id)
	}
}

func TestRemoveContactStagesBot(t *testing.T) {
	t.Parallel()

	id := types.GhostID("AbCdEf12345")
	roster := &fakeContactRemover{bot: true}
	stager := &fakeRmbotStager{}
	dispatch, capture := newCaptureDispatcher(t)

	rr := httptest.NewRecorder()
	RemoveContact(roster, stager, dispatch)(rr, newRemoveRequest("/contact?id="+string(id)))

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusNoContent, rr.Body.String())
	}
	if got := rr.Header().Get("HX-Trigger"); got != "contactsChanged" {
		t.Fatalf("❌ HX-Trigger = %q, want contactsChanged", got)
	}
	if len(stager.staged) != 1 || stager.staged[0] != id {
		t.Fatalf("❌ staged = %v, want [%s]", stager.staged, id)
	}
	if len(roster.deleted) != 0 {
		t.Fatalf("❌ deleted = %v, want no immediate delete", roster.deleted)
	}
	if _, ok := waitCapture(t, capture.got).(sweeper.Sweep); !ok {
		t.Fatal("❌ expected a sweeper.Sweep message")
	}
}

func TestRemoveContactFails(t *testing.T) {
	t.Parallel()

	roster := &fakeContactRemover{err: errors.New("storage failed")}

	rr := httptest.NewRecorder()
	RemoveContact(roster, &fakeRmbotStager{}, core.NewDispatcher())(rr, newRemoveRequest("/contact?id=AbCdEf12345"))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}

func TestRemoveContactStageFails(t *testing.T) {
	t.Parallel()

	roster := &fakeContactRemover{bot: true}
	stager := &fakeRmbotStager{err: errors.New("storage failed")}

	rr := httptest.NewRecorder()
	RemoveContact(roster, stager, core.NewDispatcher())(rr, newRemoveRequest("/contact?id=AbCdEf12345"))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
	if len(roster.deleted) != 0 {
		t.Fatalf("❌ deleted = %v, want no calls", roster.deleted)
	}
}

func TestRemoveContactRequiresID(t *testing.T) {
	t.Parallel()

	roster := &fakeContactRemover{}

	rr := httptest.NewRecorder()
	RemoveContact(roster, &fakeRmbotStager{}, core.NewDispatcher())(rr, newRemoveRequest("/contact"))

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	if len(roster.deleted) != 0 {
		t.Fatalf("❌ deleted = %v, want no calls", roster.deleted)
	}
}
