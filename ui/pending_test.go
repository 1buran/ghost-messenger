package ui

import (
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakePendingSource struct {
	rows map[types.GhostID]string
	err  error
}

func (f fakePendingSource) EachIncoming(fn func(id types.GhostID, alias string) bool) error {
	for id, alias := range f.rows {
		if !fn(id, alias) {
			break
		}
	}
	return f.err
}

func TestPendingMeetsViewRendersRequests(t *testing.T) {
	t.Parallel()

	view, err := NewPendingMeetsView(fakePendingSource{
		rows: map[types.GhostID]string{"AbCdEf12345": "Alice"},
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	html := string(view.Pending())
	for _, want := range []string{
		`id="pending-AbCdEf12345"`,
		"Alice",
		`hx-post="/meet/accept"`,
		`hx-post="/meet/decline"`,
		`hx-vals='{"id":"AbCdEf12345"}'`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("❌ pending HTML is missing %q: %s", want, html)
		}
	}
}

func TestPendingMeetsViewRendersEmptyState(t *testing.T) {
	t.Parallel()

	view, err := NewPendingMeetsView(fakePendingSource{})
	if err != nil {
		t.Fatal("❌", err)
	}

	if html := string(view.Pending()); !strings.Contains(html, "No pending meet requests.") {
		t.Fatalf("❌ pending HTML = %q, want the empty state", html)
	}
}

func TestNewPendingMeetsViewRejectsNilSource(t *testing.T) {
	t.Parallel()

	if _, err := NewPendingMeetsView(nil); err == nil {
		t.Fatal("❌ NewPendingMeetsView accepted a nil source")
	}
}
