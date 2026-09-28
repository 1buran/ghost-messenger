package events

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/dgraph-io/badger/v4"
)

func newTestDB(t *testing.T) *badger.DB {
	t.Helper()

	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestGenerateID(t *testing.T) {
	t.Parallel()

	id1, id2 := GenerateID(), GenerateID()
	if id1 == "" || id2 == "" {
		t.Fatal("❌ GenerateID returned an empty ID")
	}
	if id1 == id2 {
		t.Fatalf("❌ GenerateID returned duplicate IDs: %q", id1)
	}
	if !strings.Contains(id1, "-") {
		t.Fatalf("❌ GenerateID = %q, want a timestamp-suffix pair separated by '-'", id1)
	}
}

func TestExtractTsFromEventID(t *testing.T) {
	t.Parallel()

	if got := ExtractTsFromEventID([]byte("1775828208523200981-f2f1")); string(got) != "1775828208523200981" {
		t.Fatalf("❌ ExtractTsFromEventID = %q, want the 19-digit timestamp part", got)
	}
	if got := ExtractTsFromEventID([]byte("short")); len(got) != 0 {
		t.Fatalf("❌ ExtractTsFromEventID(short) = %q, want empty", got)
	}
}

func TestNewEventID(t *testing.T) {
	t.Parallel()

	id := NewEventID("news:html:", "topic:")
	if !strings.HasPrefix(id, "news:html:topic:") {
		t.Fatalf("❌ NewEventID = %q, want the news:html:topic: prefix", id)
	}
}

func TestRepoTrackAndIter(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	firstID, err := repo.Track("news:html:", "topic:", []byte("first"))
	if err != nil {
		t.Fatal("❌", err)
	}
	secondID, err := repo.Track("news:html:", "topic:", []byte("second"))
	if err != nil {
		t.Fatal("❌", err)
	}
	if firstID == secondID {
		t.Fatalf("❌ Track returned duplicate IDs: %q", firstID)
	}
	if _, err := repo.Track("news:html:", "other:", []byte("other")); err != nil {
		t.Fatal("❌", err)
	}

	var got [][]byte
	err = repo.Iter([]byte("news:html:"), []byte("topic:"), nil, func(id, data []byte) bool {
		got = append(got, data)
		return true
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	if len(got) != 2 {
		t.Fatalf("❌ Iter returned %d events, want 2", len(got))
	}
	if string(got[0]) != "first" || string(got[1]) != "second" {
		t.Fatalf("❌ Iter data = %q, want [first second]", got)
	}

	// Iteration starting after the first ID must only return the second event.
	// The Iter afterID is the event ID suffix (timestamp part), not the full key.
	after := []byte(firstID[len("news:html:topic:"):])
	got = nil
	err = repo.Iter([]byte("news:html:"), []byte("topic:"), after, func(id, data []byte) bool {
		got = append(got, data)
		return true
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 1 || string(got[0]) != "second" {
		t.Fatalf("❌ Iter after first = %q, want [second]", got)
	}
}

func TestRepoTrackWithTTL(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	id, err := repo.TrackWithTTL("news:text:", "topic:", []byte("data"), time.Hour)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !strings.HasPrefix(id, "news:text:topic:") {
		t.Fatalf("❌ TrackWithTTL id = %q, want the news:text:topic: prefix", id)
	}

	var found bool
	err = repo.Iter([]byte("news:text:"), []byte("topic:"), nil, func(_, data []byte) bool {
		found = bytes.Equal(data, []byte("data"))
		return true
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if !found {
		t.Fatal("❌ Iter did not find the tracked event")
	}
}
