package storage

import (
	"bytes"
	"context"
	"slices"
	"testing"

	msg "github.com/1buran/ghost-messenger/messages"
)

func newTestStore(t *testing.T) *Storage {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	store, err := InitStore(ctx, t.TempDir())
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestInitStoreAndRoomsRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	if err := store.SaveRoom("ghost-room-one"); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.SaveRoom("ghost-room-two"); err != nil {
		t.Fatal("❌", err)
	}

	rooms, err := store.LoadRooms()
	if err != nil {
		t.Fatal("❌", err)
	}
	slices.Sort(rooms)
	if !slices.Equal(rooms, []string{"ghost-room-one", "ghost-room-two"}) {
		t.Fatalf("❌ LoadRooms = %v, want [ghost-room-one ghost-room-two]", rooms)
	}

	if err := store.DeleteRoom("ghost-room-one"); err != nil {
		t.Fatal("❌", err)
	}
	rooms, err = store.LoadRooms()
	if err != nil {
		t.Fatal("❌", err)
	}
	if !slices.Equal(rooms, []string{"ghost-room-two"}) {
		t.Fatalf("❌ LoadRooms after DeleteRoom = %v, want [ghost-room-two]", rooms)
	}
}

func TestPeersRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	if err := store.SavePeer("peer-1", true); err != nil {
		t.Fatal("❌", err)
	}
	id := store.GhostID("peer-1")

	if !store.PeerSaved(id) {
		t.Fatal("❌ PeerSaved = false, want true")
	}
	if !store.BotFlag(id) || !store.IsPeerBot(id) {
		t.Fatal("❌ BotFlag = false, want true")
	}
	if got := store.Alias(id); got != "ghost-"+string(id) {
		t.Fatalf("❌ Alias = %q, want the internal placeholder", got)
	}
	if got := store.AliasPeer("peer-1"); got != "ghost-"+string(id) {
		t.Fatalf("❌ AliasPeer = %q, want the internal placeholder", got)
	}

	if err := store.SaveAlias(id, "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	if got := store.Alias(id); got != "Alice" {
		t.Fatalf("❌ Alias = %q, want Alice", got)
	}

	node, err := store.PeerNode(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if node != "peer-1" {
		t.Fatalf("❌ PeerNode = %q, want peer-1", node)
	}

	if err := store.DeletePeer(id); err != nil {
		t.Fatal("❌", err)
	}
	if store.PeerSaved(id) {
		t.Fatal("❌ PeerSaved = true after DeletePeer, want false")
	}
}

func TestSpecsRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	if err := store.UpdateSpec("ghost-1", []byte("spec")); err != nil {
		t.Fatal("❌", err)
	}

	got, err := store.LoadSpec("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(got, []byte("spec")) {
		t.Fatalf("❌ LoadSpec = %q, want spec", got)
	}

	if err := store.DeleteSpec("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := store.LoadSpec("ghost-1"); err == nil {
		t.Fatal("❌ LoadSpec succeeded after DeleteSpec, want error")
	}
}

func TestEventsRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	id, err := store.TrackEvent("news:text:", "topic:", []byte("news"))
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ TrackEvent returned an empty ID")
	}

	var got [][]byte
	err = store.IterEvents([]byte("news:text:"), []byte("topic:"), nil, func(_, data []byte) bool {
		got = append(got, data)
		return true
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 1 || !bytes.Equal(got[0], []byte("news")) {
		t.Fatalf("❌ IterEvents data = %q, want [news]", got)
	}
}

func TestMessagesRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	suffix, err := store.SaveMessage("peer-a", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(suffix) == 0 {
		t.Fatal("❌ SaveMessage returned an empty cursor")
	}

	items, err := store.LoadMessages("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 || !bytes.Equal(items[0].Data, []byte("one")) {
		t.Fatalf("❌ LoadMessages = %q, want [one]", items)
	}

	if err := store.UpdateMessageStatus([]byte("id-1"), func(msg.Status) msg.Status {
		return msg.Sent
	}); err != nil {
		t.Fatal("❌", err)
	}

	feed, err := store.FeedMessages(nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(feed) != 1 || feed[0].Status != msg.Sent {
		t.Fatalf("❌ FeedMessages = %+v, want one Sent item", feed)
	}

	body, err := store.RawMessage([]byte("id-1"))
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(body, []byte("one")) {
		t.Fatalf("❌ RawMessage = %q, want one", body)
	}
}
