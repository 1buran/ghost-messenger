package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

type fakeContactRoster struct {
	id      types.GhostID
	saved   map[types.GhostID]bool
	aliases map[types.GhostID]string
	added   []types.PeerID
	set     map[types.GhostID]string
}

func (f *fakeContactRoster) Add(peer types.PeerID, _ bool) error {
	f.added = append(f.added, peer)
	f.saved[f.id] = true
	return nil
}

func (f *fakeContactRoster) Alias(id types.GhostID) string { return f.aliases[id] }

func (f *fakeContactRoster) ID(types.PeerID) types.GhostID { return f.id }

func (f *fakeContactRoster) Saved(id types.GhostID) bool { return f.saved[id] }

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

	rr := httptest.NewRecorder()
	AddContact(roster, "own")(rr, newContactRequest(t, identity.Invite(peer, "Alice")))

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusNoContent, rr.Body.String())
	}
	if len(roster.added) != 1 || roster.added[0] != peer {
		t.Fatalf("❌ added = %v, want [%s]", roster.added, peer)
	}
	if got := roster.set[roster.id]; got != "Alice" {
		t.Fatalf("❌ alias = %q, want Alice", got)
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
	AddContact(roster, "own")(rr, newContactRequest(t, string(peer)))

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusNoContent, rr.Body.String())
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
	AddContact(roster, roster.id)(rr, newContactRequest(t, string(peer)))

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
	AddContact(roster, "own")(rr, newContactRequest(t, "not a link"))

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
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

	rr := httptest.NewRecorder()
	AddContact(roster, "own")(rr, newContactRequest(t, identity.Invite(peer, "Alice")))

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ added = %v, want no calls", roster.added)
	}
	if len(roster.set) != 0 {
		t.Fatalf("❌ SetAlias calls = %v, want none", roster.set)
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
	AddContact(roster, "own")(rr, newContactRequest(t, identity.Invite(peer, "Alice")))

	if rr.Code != http.StatusNoContent {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNoContent)
	}
	if got := roster.set[id]; got != "Alice" {
		t.Fatalf("❌ alias = %q, want Alice", got)
	}
}
