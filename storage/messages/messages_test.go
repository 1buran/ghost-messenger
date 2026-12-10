package messages

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

func newTestRepo(t *testing.T) *Repo {
	t.Helper()

	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return New(db)
}

func TestSaveLoadFeedAndRawMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		history := newTestRepo(t)

		saves := []struct {
			peer types.GhostID
			id   []byte
			data []byte
		}{
			{peer: "peer-a", id: []byte("id-1"), data: []byte("one")},
			{peer: "peer-a", id: []byte("id-2"), data: []byte("two")},
			{peer: "peer-b", id: []byte("id-3"), data: []byte("three")},
		}
		for _, s := range saves {
			if _, err := history.Save(s.peer, s.id, s.data, msg.Pending, msg.Outgoing); err != nil {
				t.Fatal("❌", err)
			}
			time.Sleep(time.Millisecond)
		}

		loaded, err := history.Load("peer-a", nil, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(loaded) != 2 {
			t.Fatalf("❌ Load(peer-a) returned %d messages, want 2", len(loaded))
		}
		if !bytes.Equal(loaded[0].Data, []byte("one")) || !bytes.Equal(loaded[1].Data, []byte("two")) {
			t.Fatalf("❌ Load(peer-a) = %v, want [one two]", loaded)
		}
		if len(loaded[0].Cursor) == 0 {
			t.Fatal("❌ Load(peer-a) returned an empty cursor")
		}

		older, err := history.Load("peer-a", loaded[1].Cursor, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(older) != 1 || !bytes.Equal(older[0].Data, []byte("one")) {
			t.Fatalf("❌ Load(peer-a, before second) = %v, want [one]", older)
		}

		none, err := history.Load("peer-a", loaded[0].Cursor, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(none) != 0 {
			t.Fatalf("❌ Load(peer-a, before first) = %v, want empty", none)
		}

		other, err := history.Load("peer-b", nil, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(other) != 1 || !bytes.Equal(other[0].Data, []byte("three")) {
			t.Fatalf("❌ Load(peer-b) = %v, want [three]", other)
		}

		feed, err := history.Feed(nil, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(feed) != 3 {
			t.Fatalf("❌ Feed() returned %d messages, want 3", len(feed))
		}
		if !bytes.Equal(feed[0].Data, []byte("one")) ||
			!bytes.Equal(feed[1].Data, []byte("two")) ||
			!bytes.Equal(feed[2].Data, []byte("three")) {
			t.Fatalf("❌ Feed() = %v, want [one two three]", feed)
		}

		feedOlder, err := history.Feed(feed[1].Cursor, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(feedOlder) != 1 || !bytes.Equal(feedOlder[0].Data, []byte("one")) {
			t.Fatalf("❌ Feed(before second) = %v, want [one]", feedOlder)
		}

		body, err := history.RawMessage([]byte("id-2"))
		if err != nil {
			t.Fatal("❌", err)
		}
		if !bytes.Equal(body, []byte("two")) {
			t.Fatalf("❌ RawMessage(id-2) = %q, want two", body)
		}

		if _, err := history.RawMessage([]byte("missing")); !errors.Is(err, msg.ErrNotFound) {
			t.Fatalf("❌ RawMessage(missing) error = %v, want ErrKeyNotFound", err)
		}
	})
}

func TestLoadPagination(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		history := newTestRepo(t)

		ids := [][]byte{[]byte("id-1"), []byte("id-2"), []byte("id-3"), []byte("id-4"), []byte("id-5")}
		bodies := [][]byte{[]byte("one"), []byte("two"), []byte("three"), []byte("four"), []byte("five")}
		for i := range ids {
			if _, err := history.Save("peer-a", ids[i], bodies[i], msg.Pending, msg.Outgoing); err != nil {
				t.Fatal("❌", err)
			}
			time.Sleep(time.Millisecond)
		}

		page, err := history.Load("peer-a", nil, 2)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(page) != 2 || !bytes.Equal(page[0].Data, []byte("four")) || !bytes.Equal(page[1].Data, []byte("five")) {
			t.Fatalf("❌ first page = %v, want [four five]", page)
		}

		page, err = history.Load("peer-a", page[0].Cursor, 2)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(page) != 2 || !bytes.Equal(page[0].Data, []byte("two")) || !bytes.Equal(page[1].Data, []byte("three")) {
			t.Fatalf("❌ second page = %v, want [two three]", page)
		}

		page, err = history.Load("peer-a", page[0].Cursor, 2)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(page) != 1 || !bytes.Equal(page[0].Data, []byte("one")) {
			t.Fatalf("❌ third page = %v, want [one]", page)
		}

		page, err = history.Load("peer-a", page[0].Cursor, 2)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(page) != 0 {
			t.Fatalf("❌ fourth page = %v, want empty", page)
		}
	})
}

func TestSaveRejectsDuplicateID(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	if _, err := history.Save("peer-a", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := history.Save("peer-a", []byte("id-1"), []byte("again"), msg.Pending, msg.Outgoing); !errors.Is(err, msg.ErrDuplicate) {
		t.Fatalf("❌ second save error = %v, want ErrDuplicate", err)
	}

	items, err := history.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 || !bytes.Equal(items[0].Data, []byte("one")) {
		t.Fatalf("❌ Load(peer-a) = %v, want one stored copy of [one]", items)
	}
}

func TestSaveRejectsEmptyInput(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	if _, err := history.Save("", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing); err == nil {
		t.Fatal("❌ Save with an empty peer succeeded, want an error")
	}
	if _, err := history.Save("peer-a", nil, []byte("one"), msg.Pending, msg.Outgoing); err == nil {
		t.Fatal("❌ Save with an empty ID succeeded, want an error")
	}
}

func TestSaveRejectsUnknownStatus(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	if _, err := history.Save("peer-a", []byte("id-1"), []byte("one"), msg.Unknown, msg.Outgoing); err == nil {
		t.Fatal("❌ Save with an unknown status succeeded, want an error")
	}
}

func TestSaveLoadMeta(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	if _, err := history.Save("peer-a", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	items, err := history.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 {
		t.Fatalf("❌ Load returned %d items, want 1", len(items))
	}
	if items[0].Peer != "peer-a" || items[0].Direction != msg.Outgoing || items[0].Status != msg.Pending {
		t.Fatalf("❌ Load meta = %+v, want peer-a, Outgoing and Pending", items[0])
	}

	feed, err := history.Feed(nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(feed) != 1 {
		t.Fatalf("❌ Feed returned %d items, want 1", len(feed))
	}
	if feed[0].Peer != "peer-a" || feed[0].Direction != msg.Outgoing || feed[0].Status != msg.Pending {
		t.Fatalf("❌ Feed meta = %+v, want peer-a, Outgoing and Pending", feed[0])
	}
}

func TestMetaRoundTrip(t *testing.T) {
	t.Parallel()

	id := []byte("id-1")
	value, err := appendMeta(nil, msg.Sent, msg.Outgoing, "peer-a")
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(value) != 2+len("peer-a") {
		t.Fatalf("❌ meta length = %d, want %d", len(value), 2+len("peer-a"))
	}
	if value[0] != byte(msg.Sent) || value[1] != byte(msg.Outgoing) {
		t.Fatalf("❌ meta header = %v, want [Sent][Outgoing]", value[:2])
	}
	if !bytes.Equal(value[2:], []byte("peer-a")) {
		t.Fatalf("❌ meta body = %v, want peer-a", value[2:])
	}

	m, err := parseMeta(value, id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if m.status != msg.Sent || m.direction != msg.Outgoing || m.peer != "peer-a" {
		t.Fatalf("❌ parsed meta = %+v, want Sent, Outgoing and peer-a", m)
	}
}

func TestParseMetaRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	id := []byte("id-1")
	valid := func(status, direction byte, peer string) []byte {
		value := make([]byte, 0, 2+len(peer))
		value = append(value, status, direction)
		return append(value, peer...)
	}

	tests := []struct {
		name  string
		value []byte
	}{
		{name: "short", value: []byte{byte(msg.Pending), byte(msg.Outgoing)}},
		{name: "unknown status", value: valid(0, byte(msg.Outgoing), "peer")},
		{name: "unknown direction", value: valid(byte(msg.Pending), 2, "peer")},
		{name: "incoming not received", value: valid(byte(msg.Pending), byte(msg.Incoming), "peer")},
		{name: "outgoing received", value: valid(byte(msg.Received), byte(msg.Outgoing), "peer")},
		{name: "empty peer", value: valid(byte(msg.Pending), byte(msg.Outgoing), "")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := parseMeta(tt.value, id); err == nil {
				t.Fatalf("❌ parseMeta(%v) succeeded, want an error", tt.value)
			}
		})
	}
}

func TestUpdateStatus(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	if _, err := history.Save("peer-a", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	var current msg.Status
	err := history.UpdateStatus([]byte("id-1"), func(status msg.Status) msg.Status {
		current = status
		return msg.Sent
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if current != msg.Pending {
		t.Fatalf("❌ current status = %v, want Pending", current)
	}

	items, err := history.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 {
		t.Fatalf("❌ Load returned %d items, want 1", len(items))
	}
	if items[0].Status != msg.Sent {
		t.Fatalf("❌ updated status = %v, want Sent", items[0].Status)
	}
	if items[0].Peer != "peer-a" || items[0].Direction != msg.Outgoing {
		t.Fatalf("❌ meta changed on status update: %+v", items[0])
	}
}

func TestUpdateStatusNotFound(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	err := history.UpdateStatus([]byte("missing"), func(msg.Status) msg.Status {
		return msg.Sent
	})
	if !errors.Is(err, msg.ErrNotFound) {
		t.Fatalf("❌ UpdateStatus(missing) error = %v, want ErrNotFound", err)
	}
}

func TestLoadSkipsLegacyWithoutMeta(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	_, err := history.Save("peer-a", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing)
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := history.db.Update(func(txn *badger.Txn) error {
		return txn.Delete(metaKey([]byte("id-1")))
	}); err != nil {
		t.Fatal("❌", err)
	}

	items, err := history.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 0 {
		t.Fatalf("❌ legacy record without meta was returned: %+v", items)
	}
}

func TestLoadSkipsDanglingIndex(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	if _, err := history.Save("peer-a", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	suffix, err := history.Save("peer-a", []byte("id-2"), []byte("two"), msg.Pending, msg.Outgoing)
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := history.db.Update(func(txn *badger.Txn) error {
		return txn.Delete(bodyKey(suffix))
	}); err != nil {
		t.Fatal("❌", err)
	}

	items, err := history.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 || !bytes.Equal(items[0].Data, []byte("one")) {
		t.Fatalf("❌ Load(peer-a) = %v, want [one]", items)
	}
}

func TestAppendNanoUsesFixedWidth(t *testing.T) {
	t.Parallel()

	if got := appendNano(nil, 100); !bytes.Equal(got, []byte("0000000000000000100")) {
		t.Fatalf("❌ appendNano(100) = %q, want a 19-digit zero-padded value", got)
	}
	if got := appendNano(nil, 0); !bytes.Equal(got, []byte("0000000000000000000")) {
		t.Fatalf("❌ appendNano(0) = %q, want 19 zeros", got)
	}
}

func TestSaveDeduplicatesConcurrentWriters(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Go(func() {
			_, err := history.Save("peer-a", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing)
			results <- err
		})
	}
	wg.Wait()
	close(results)

	var stored, duplicates int
	for err := range results {
		switch {
		case err == nil:
			stored++
		case errors.Is(err, msg.ErrDuplicate):
			duplicates++
		default:
			t.Fatalf("❌ concurrent save error = %v, want nil or ErrDuplicate", err)
		}
	}
	if stored != 1 || duplicates != 1 {
		t.Fatalf("❌ stored=%d duplicates=%d, want one of each", stored, duplicates)
	}
}

func TestDeleteRemovesPeerMessages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		history := newTestRepo(t)

		saves := []struct {
			peer types.GhostID
			id   []byte
		}{
			{peer: "peer-a", id: []byte("id-1")},
			{peer: "peer-a", id: []byte("id-2")},
			{peer: "peer-b", id: []byte("id-3")},
		}
		for _, s := range saves {
			if _, err := history.Save(s.peer, s.id, []byte("body"), msg.Received, msg.Incoming); err != nil {
				t.Fatal("❌", err)
			}
			time.Sleep(time.Millisecond)
		}

		if err := history.Delete("peer-a"); err != nil {
			t.Fatal("❌", err)
		}
		if err := history.Delete("peer-a"); err != nil { // idempotent
			t.Fatal("❌", err)
		}

		got, err := history.Load("peer-a", nil, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(got) != 0 {
			t.Fatalf("❌ Load(peer-a) returned %d messages, want none", len(got))
		}

		feed, err := history.Feed(nil, 10)
		if err != nil {
			t.Fatal("❌", err)
		}
		if len(feed) != 1 || feed[0].Peer != "peer-b" {
			t.Fatalf("❌ Feed = %+v, want only peer-b", feed)
		}

		if _, err := history.RawMessage([]byte("id-1")); !errors.Is(err, msg.ErrNotFound) {
			t.Fatalf("❌ RawMessage(id-1) error = %v, want ErrKeyNotFound", err)
		}
		if _, err := history.RawMessage([]byte("id-3")); err != nil {
			t.Fatalf("❌ RawMessage(id-3) error = %v, want nil", err)
		}

		if n := countPrefix(t, history, bodyPrefix); n != 1 {
			t.Fatalf("❌ message bodies = %d, want 1", n)
		}
		if n := countPrefix(t, history, metaPrefix); n != 1 {
			t.Fatalf("❌ message metadata = %d, want 1", n)
		}
		if n := countPrefix(t, history, peerKeyPrefix("peer-a")); n != 0 {
			t.Fatalf("❌ peer-a index keys = %d, want 0", n)
		}
	})
}

func TestReactionsLoadAndDelete(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)
	if _, err := history.Save("peer-a", []byte("id-1"), []byte("one"), msg.Received, msg.Incoming); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := history.Save("peer-b", []byte("id-2"), []byte("two"), msg.Received, msg.Incoming); err != nil {
		t.Fatal("❌", err)
	}
	if err := history.SaveReaction("id-1", "peer-b", "heart"); err != nil {
		t.Fatal("❌", err)
	}
	if err := history.SaveReaction("id-1", "me", "joy"); err != nil {
		t.Fatal("❌", err)
	}
	if err := history.SaveReaction("id-2", "peer-a", "poop"); err != nil {
		t.Fatal("❌", err)
	}

	loaded, err := history.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("❌ Load(peer-a) returned %d messages, want 1", len(loaded))
	}
	if loaded[0].Reactions["peer-b"] != "heart" || loaded[0].Reactions["me"] != "joy" {
		t.Fatalf("❌ reactions = %v, want peer-b=heart me=joy", loaded[0].Reactions)
	}

	feed, err := history.Feed(nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(feed) != 2 {
		t.Fatalf("❌ Feed() returned %d messages, want 2", len(feed))
	}
	var peerBReactions map[types.GhostID]string
	for _, item := range feed {
		if item.Peer == "peer-b" {
			peerBReactions = item.Reactions
		}
	}
	if peerBReactions["peer-a"] != "poop" {
		t.Fatalf("❌ peer-b reactions = %v, want peer-a=poop", peerBReactions)
	}

	if err := history.Delete("peer-a"); err != nil {
		t.Fatal("❌", err)
	}
	if n := countPrefix(t, history, reactPrefix); n != 1 {
		t.Fatalf("❌ reaction keys after Delete = %d, want 1", n)
	}

	feed, err = history.Feed(nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(feed) != 1 || feed[0].Peer != "peer-b" {
		t.Fatalf("❌ Feed after Delete = %+v, want only peer-b", feed)
	}
	if feed[0].Reactions["peer-a"] != "poop" {
		t.Fatalf("❌ peer-b reactions after Delete = %v, want peer-a=poop", feed[0].Reactions)
	}
}

func TestSaveReactionReplacesSameAuthor(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)
	if _, err := history.Save("peer-a", []byte("id-1"), []byte("body"), msg.Received, msg.Incoming); err != nil {
		t.Fatal("❌", err)
	}
	if err := history.SaveReaction("id-1", "peer-a", "heart"); err != nil {
		t.Fatal("❌", err)
	}
	if err := history.SaveReaction("id-1", "peer-a", "hundred"); err != nil {
		t.Fatal("❌", err)
	}

	loaded, err := history.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(loaded) != 1 || len(loaded[0].Reactions) != 1 || loaded[0].Reactions["peer-a"] != "hundred" {
		t.Fatalf("❌ reactions = %v, want only peer-a=hundred", loaded[0].Reactions)
	}
}

func TestSaveReactionRejectsEmptyFields(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)
	tests := map[string]struct {
		msgID  string
		author types.GhostID
		code   string
	}{
		"empty message id": {msgID: "", author: "peer-1", code: "heart"},
		"empty author":     {msgID: "id-1", author: "", code: "heart"},
		"empty code":       {msgID: "id-1", author: "peer-1", code: ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if err := history.SaveReaction(tt.msgID, tt.author, tt.code); err == nil {
				t.Fatal("❌ SaveReaction succeeded, want an error")
			}
		})
	}
}

func TestDeleteRejectsEmptyPeer(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)

	if err := history.Delete(""); err == nil {
		t.Fatal("❌ Delete(empty) error = nil, want an error")
	}
}

func countPrefix(t *testing.T, repo *Repo, prefix []byte) int {
	t.Helper()

	var n int
	err := repo.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = false
		it := txn.NewIterator(opts)
		defer it.Close()
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			n++
		}
		return nil
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	return n
}

func TestDeleteRemovesMoreThanOneBatch(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)
	const total = deleteBatch + 10
	for i := range total {
		id := []byte(fmt.Sprintf("id-%d", i))
		if _, err := history.Save("peer-a", id, []byte("body"), msg.Received, msg.Incoming); err != nil {
			t.Fatal("❌", err)
		}
	}
	if _, err := history.Save("peer-b", []byte("keep"), []byte("body"), msg.Received, msg.Incoming); err != nil {
		t.Fatal("❌", err)
	}

	if err := history.Delete("peer-a"); err != nil {
		t.Fatal("❌", err)
	}

	if n := countPrefix(t, history, peerKeyPrefix("peer-a")); n != 0 {
		t.Fatalf("❌ peer-a index keys = %d, want 0", n)
	}
	if n := countPrefix(t, history, bodyPrefix); n != 1 {
		t.Fatalf("❌ message bodies = %d, want 1", n)
	}
	if n := countPrefix(t, history, metaPrefix); n != 1 {
		t.Fatalf("❌ message metadata = %d, want 1", n)
	}

	feed, err := history.Feed(nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(feed) != 1 || feed[0].Peer != "peer-b" {
		t.Fatalf("❌ Feed = %+v, want only peer-b", feed)
	}
	if _, err := history.RawMessage([]byte("id-0")); !errors.Is(err, msg.ErrNotFound) {
		t.Fatalf("❌ RawMessage(id-0) error = %v, want ErrKeyNotFound", err)
	}
	if _, err := history.RawMessage([]byte(fmt.Sprintf("id-%d", total-1))); !errors.Is(err, msg.ErrNotFound) {
		t.Fatalf("❌ RawMessage(last) error = %v, want ErrKeyNotFound", err)
	}
	body, err := history.RawMessage([]byte("keep"))
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(body, []byte("body")) {
		t.Fatalf("❌ RawMessage(keep) = %q, want body", body)
	}
}

func TestAfterReturnsMessagesAfterID(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)
	for _, item := range []struct {
		peer types.GhostID
		id   string
	}{
		{"peer-a", "018f0000-0000-7000-8000-000000000001"},
		{"peer-b", "018f0000-0000-7000-8000-000000000002"},
		{"peer-a", "018f0000-0000-7000-8000-000000000003"},
	} {
		if _, err := history.Save(item.peer, []byte(item.id), []byte(item.id), msg.Pending, msg.Outgoing); err != nil {
			t.Fatal("❌", err)
		}
		time.Sleep(time.Millisecond)
	}

	items, err := history.After("peer-a", []byte("018f0000-0000-7000-8000-000000000001"), 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 || string(items[0].Data) != "018f0000-0000-7000-8000-000000000003" {
		t.Fatalf("❌ After(peer-a, id-1) = %v, want id-3", items)
	}
	if items, err := history.After("peer-a", []byte("missing"), 10); err != nil || len(items) != 0 {
		t.Fatalf("❌ After with an unknown cursor = %v/%v, want empty", items, err)
	}
}

func TestSaveReactionEventUsesLastWriterWins(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)
	if err := history.SaveReactionEvent("id-1", "peer-a", "heart", "event-b"); err != nil {
		t.Fatal("❌", err)
	}
	if err := history.SaveReactionEvent("id-1", "peer-a", "joy", "event-a"); err != nil {
		t.Fatal("❌", err)
	}
	code, ok, err := history.Reaction("id-1", "peer-a")
	if err != nil || !ok || code != "heart" {
		t.Fatalf("❌ reaction = %q/%v/%v, want heart", code, ok, err)
	}

	if err := history.DeleteReactionEvent("id-1", "peer-a", "event-c"); err != nil {
		t.Fatal("❌", err)
	}
	if code, ok, err := history.Reaction("id-1", "peer-a"); err != nil || ok || code != "" {
		t.Fatalf("❌ reaction after delete = %q/%v/%v, want empty", code, ok, err)
	}
	if err := history.SaveReactionEvent("id-1", "peer-a", "joy", "event-d"); err != nil {
		t.Fatal("❌", err)
	}
	if code, ok, err := history.Reaction("id-1", "peer-a"); err != nil || !ok || code != "joy" {
		t.Fatalf("❌ reaction after newer event = %q/%v/%v, want joy", code, ok, err)
	}
}

func TestSaveSyncedUsesIDAsCursor(t *testing.T) {
	t.Parallel()

	history := newTestRepo(t)
	if _, err := history.SaveSynced(
		"peer-a", []byte("id-1"), []byte("one"), msg.WaitForAck, msg.Outgoing,
	); err != nil {
		t.Fatal("❌", err)
	}
	message, err := history.Message([]byte("id-1"))
	if err != nil {
		t.Fatal("❌", err)
	}
	if string(message.Cursor) != "id-1" {
		t.Fatalf("❌ cursor = %q, want id-1", message.Cursor)
	}
}
