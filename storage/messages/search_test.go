package messages

import (
	"bytes"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

func TestSearchPaginatesMatchingMessages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		history := newTestRepo(t)

		bodies := []string{"one", "two", "three", "four", "five"}
		for i, body := range bodies {
			peer := types.GhostID("peer-a")
			if body == "five" {
				peer = "peer-b"
			}
			if _, err := history.Save(peer, []byte("id-"+strconv.Itoa(i)), []byte(body), msg.Received, msg.Incoming); err != nil {
				t.Fatal("❌", err)
			}
			time.Sleep(time.Millisecond)
		}

		prefilter := func(data []byte) bool {
			return bytes.Contains(data, []byte("o"))
		}
		keep := func(item msg.Message) bool {
			return bytes.Contains(item.Data, []byte("o"))
		}

		page, err := history.Search("peer-a", nil, 2, prefilter, keep)
		if err != nil {
			t.Fatal("❌", err)
		}
		if got := messageBodies(page); !slices.Equal(got, []string{"two", "four"}) {
			t.Fatalf("❌ Search() = %v, want [two four]", got)
		}

		older, err := history.Search("peer-a", page[0].Cursor, 2, prefilter, keep)
		if err != nil {
			t.Fatal("❌", err)
		}
		if got := messageBodies(older); !slices.Equal(got, []string{"one"}) {
			t.Fatalf("❌ Search(before two) = %v, want [one]", got)
		}

		other, err := history.Search("peer-b", nil, 2, prefilter, keep)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(other) != 0 {
			t.Fatalf("❌ Search(peer-b) = %v, want empty", messageBodies(other))
		}

		if _, err := history.Search("peer-a", nil, 2, nil, keep); err == nil {
			t.Fatal("❌ Search(nil prefilter) error = nil")
		}
	})
}

func TestAroundIncludesTheCursor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		history := newTestRepo(t)

		bodies := []string{"one", "two", "three", "four", "five"}
		for i, body := range bodies {
			if _, err := history.Save("peer-a", []byte("id-"+strconv.Itoa(i)), []byte(body), msg.Received, msg.Incoming); err != nil {
				t.Fatal("❌", err)
			}
			time.Sleep(time.Millisecond)
		}

		all, err := history.Load("peer-a", nil, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(all) != len(bodies) {
			t.Fatalf("❌ Load() returned %d messages, want %d", len(all), len(bodies))
		}
		cursor := all[2].Cursor

		window, err := history.Around("peer-a", cursor, 1, 1)
		if err != nil {
			t.Fatal("❌", err)
		}
		if got := messageBodies(window); !slices.Equal(got, []string{"two", "three", "four"}) {
			t.Fatalf("❌ Around() = %v, want [two three four]", got)
		}

		global, err := history.Around("", cursor, 1, 1)
		if err != nil {
			t.Fatal("❌", err)
		}
		if got := messageBodies(global); !slices.Equal(got, []string{"two", "three", "four"}) {
			t.Fatalf("❌ Around(global) = %v, want [two three four]", got)
		}

		noNewer, err := history.Around("peer-a", cursor, 2, 0)
		if err != nil {
			t.Fatal("❌", err)
		}
		if got := messageBodies(noNewer); !slices.Equal(got, []string{"one", "two", "three"}) {
			t.Fatalf("❌ Around(no newer) = %v, want [one two three]", got)
		}
	})
}

func messageBodies(items []msg.Message) []string {
	bodies := make([]string, len(items))
	for i, item := range items {
		bodies[i] = string(item.Data)
	}
	return bodies
}
