package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakeContactTagger struct {
	saved   bool
	alias   string
	tags    []string
	added   []string
	deleted []string
	err     error
}

func (f *fakeContactTagger) Saved(types.GhostID) bool   { return f.saved }
func (f *fakeContactTagger) Alias(types.GhostID) string { return f.alias }

func (f *fakeContactTagger) Tags(types.GhostID) ([]string, error) { return f.tags, f.err }

func (f *fakeContactTagger) AddTag(_ types.GhostID, tag string) error {
	if f.err != nil {
		return f.err
	}
	f.added = append(f.added, tag)
	f.tags = append(f.tags, tag)
	return nil
}

func (f *fakeContactTagger) DeleteTag(_ types.GhostID, tag string) error {
	if f.err != nil {
		return f.err
	}
	f.deleted = append(f.deleted, tag)

	tags := f.tags[:0]
	for _, item := range f.tags {
		if item != tag {
			tags = append(tags, item)
		}
	}
	f.tags = tags
	return nil
}

// testTagsPanel keeps the handler tests independent of the HTML template; the
// template itself is covered by ui.TagsPanel tests.
func testTagsPanel(id types.GhostID, alias string, tags []string) []byte {
	return []byte(string(id) + "|" + alias + "|" + strings.Join(tags, ","))
}

func newTagsRequest(method, target, body string) *http.Request {
	req := httptest.NewRequestWithContext(
		context.Background(), method, target, strings.NewReader(body))
	req.SetPathValue("id", "AbCdEf12345")
	return req
}

func TestContactTagsList(t *testing.T) {
	t.Parallel()

	tagger := &fakeContactTagger{saved: true, alias: "Alice", tags: []string{"Gym", "Gram"}}
	rr := httptest.NewRecorder()
	ContactTags(tagger, testTagsPanel)(rr, newTagsRequest(
		http.MethodGet, "/contacts/tags/AbCdEf12345", ""))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("❌ Content-Type = %q, want text/html; charset=utf-8", got)
	}
	if got := rr.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("❌ Cache-Control = %q, want no-store", got)
	}
	if got := rr.Header().Get("HX-Trigger"); got != "" {
		t.Fatalf("❌ HX-Trigger = %q, want empty on GET", got)
	}
	if got, want := rr.Body.String(), "AbCdEf12345|Alice|Gym,Gram"; got != want {
		t.Fatalf("❌ body = %q, want %q", got, want)
	}
}

func TestContactTagsAdd(t *testing.T) {
	t.Parallel()

	tagger := &fakeContactTagger{saved: true, alias: "Alice", tags: []string{"Gram"}}
	form := url.Values{"tag": {"  Gym  "}}
	req := newTagsRequest(http.MethodPut, "/contacts/tags/AbCdEf12345", form.Encode())
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	AddContactTag(tagger, testTagsPanel)(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusCreated, rr.Body.String())
	}
	if got := rr.Header().Get("HX-Trigger"); got != "contactsChanged" {
		t.Fatalf("❌ HX-Trigger = %q, want contactsChanged", got)
	}
	if !slices.Equal(tagger.added, []string{"Gym"}) {
		t.Fatalf("❌ added = %v, want [Gym]", tagger.added)
	}
	if got, want := rr.Body.String(), "AbCdEf12345|Alice|Gram,Gym"; got != want {
		t.Fatalf("❌ body = %q, want %q", got, want)
	}
}

func TestContactTagsSanitizesTag(t *testing.T) {
	t.Parallel()

	tagger := &fakeContactTagger{saved: true, alias: "Alice"}
	form := url.Values{"tag": {"  <b>Gym</b>  "}}
	req := newTagsRequest(http.MethodPut, "/contacts/tags/AbCdEf12345", form.Encode())
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	AddContactTag(tagger, testTagsPanel)(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusCreated, rr.Body.String())
	}
	if !slices.Equal(tagger.added, []string{"Gym"}) {
		t.Fatalf("❌ added = %v, want [Gym]", tagger.added)
	}
}

func TestContactTagsDelete(t *testing.T) {
	t.Parallel()

	tagger := &fakeContactTagger{saved: true, alias: "Alice", tags: []string{"Gym", "Gram"}}
	rr := httptest.NewRecorder()
	RemoveContactTag(tagger, testTagsPanel)(rr, newTagsRequest(
		http.MethodDelete, "/contacts/tags/AbCdEf12345?tag=Gym", ""))

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if got := rr.Header().Get("HX-Trigger"); got != "contactsChanged" {
		t.Fatalf("❌ HX-Trigger = %q, want contactsChanged", got)
	}
	if !slices.Equal(tagger.deleted, []string{"Gym"}) {
		t.Fatalf("❌ deleted = %v, want [Gym]", tagger.deleted)
	}
	if got, want := rr.Body.String(), "AbCdEf12345|Alice|Gram"; got != want {
		t.Fatalf("❌ body = %q, want %q", got, want)
	}
}

func TestContactTagsRequiresSavedContact(t *testing.T) {
	t.Parallel()

	tagger := &fakeContactTagger{}
	rr := httptest.NewRecorder()
	ContactTags(tagger, testTagsPanel)(rr, newTagsRequest(
		http.MethodGet, "/contacts/tags/missing", ""))

	if rr.Code != http.StatusNotFound {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestContactTagsRejectsInvalidTag(t *testing.T) {
	t.Parallel()

	tagger := &fakeContactTagger{saved: true}

	rr := httptest.NewRecorder()
	RemoveContactTag(tagger, testTagsPanel)(rr, newTagsRequest(
		http.MethodDelete, "/contacts/tags/AbCdEf12345", ""))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ delete without a tag status = %d, want %d", rr.Code, http.StatusBadRequest)
	}

	form := url.Values{"tag": {"  "}}
	req := newTagsRequest(http.MethodPut, "/contacts/tags/AbCdEf12345", form.Encode())
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr = httptest.NewRecorder()
	AddContactTag(tagger, testTagsPanel)(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ blank tag status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	if len(tagger.added) != 0 || len(tagger.deleted) != 0 {
		t.Fatalf("❌ mutations = (%v, %v), want none", tagger.added, tagger.deleted)
	}
}

func TestContactTagsStorageFailure(t *testing.T) {
	t.Parallel()

	tagger := &fakeContactTagger{saved: true, err: errors.New("storage failed")}
	rr := httptest.NewRecorder()
	ContactTags(tagger, testTagsPanel)(rr, newTagsRequest(
		http.MethodGet, "/contacts/tags/AbCdEf12345", ""))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}

func TestContactTagsRenderFailure(t *testing.T) {
	t.Parallel()

	tagger := &fakeContactTagger{saved: true}
	rr := httptest.NewRecorder()
	ContactTags(tagger, func(types.GhostID, string, []string) []byte { return nil })(rr, newTagsRequest(
		http.MethodGet, "/contacts/tags/AbCdEf12345", ""))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
}
