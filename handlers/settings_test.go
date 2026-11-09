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

	"github.com/1buran/ghost-messenger/domain"
)

type fakeQuickReactions struct {
	reactions []domain.Reaction
	slot      int
	code      string
	err       error
	set       bool
}

func newFakeQuickReactions() *fakeQuickReactions {
	return &fakeQuickReactions{reactions: slices.Clone(domain.QuickReactions)}
}

func (f *fakeQuickReactions) QuickReactions() []domain.Reaction {
	return f.reactions
}

func (f *fakeQuickReactions) SetQuickReaction(slot int, code string) error {
	f.set, f.slot, f.code = true, slot, code
	if f.err != nil {
		return f.err
	}
	reaction, ok := domain.ReactionByCode(code)
	if !ok || slot < 0 || slot >= len(f.reactions) {
		return nil
	}
	f.reactions[slot] = reaction
	return nil
}

func TestQuickReactionUpdatesSlot(t *testing.T) {
	t.Parallel()

	quick := newFakeQuickReactions()
	form := url.Values{"slot": {"0"}, "code": {"joy"}}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/quick", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	QuickReaction(quick)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200: %s", rr.Code, rr.Body.String())
	}
	if !quick.set || quick.slot != 0 || quick.code != "joy" {
		t.Fatalf("❌ SetQuickReaction(%d, %q), want (0, joy)", quick.slot, quick.code)
	}
	for _, want := range []string{"openQuickPicker(0)", "😂", `id="msg-menu-quick"`, `hx-swap-oob="innerHTML"`, `id="reaction-quick"`} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ response does not contain %q: %s", want, rr.Body.String())
		}
	}
}

func TestQuickReactionRejectsInvalid(t *testing.T) {
	t.Parallel()

	tests := map[string]url.Values{
		"bad slot":  {"slot": {"x"}, "code": {"joy"}},
		"out range": {"slot": {"8"}, "code": {"joy"}},
		"bad code":  {"slot": {"0"}, "code": {"retired"}},
	}
	for name, form := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			quick := newFakeQuickReactions()
			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/quick", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rr := httptest.NewRecorder()

			QuickReaction(quick)(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("❌ status = %d, want 400", rr.Code)
			}
			if quick.set {
				t.Fatal("❌ SetQuickReaction was called for an invalid request")
			}
		})
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/settings/quick", nil)
	rr := httptest.NewRecorder()
	QuickReaction(newFakeQuickReactions())(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ GET status = %d, want 405", rr.Code)
	}
}

func TestQuickReactionStoreError(t *testing.T) {
	t.Parallel()

	quick := newFakeQuickReactions()
	quick.err = errors.New("boom")
	form := url.Values{"slot": {"0"}, "code": {"joy"}}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/quick", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	QuickReaction(quick)(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want 500", rr.Code)
	}
}
