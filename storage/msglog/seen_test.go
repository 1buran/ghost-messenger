package msglog

import (
	"maps"
	"testing"
)

func TestSeenVectorRoundTrip(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	store := seenRepo{db: repo.db}
	first := OriginKey{Account: "account-a", Device: "device-a", Gen: 1}
	second := OriginKey{Account: "account-b", Device: "device-b", Gen: 2}

	if err := store.set("peer-a", first, 5); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.set("peer-a", second, 2); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.set("peer-b", first, 7); err != nil {
		t.Fatal("❌", err)
	}

	seen, err := store.vector("peer-a")
	if err != nil {
		t.Fatal("❌", err)
	}
	want := map[OriginKey]uint64{first: 5, second: 2}
	if !maps.Equal(seen, want) {
		t.Fatalf("❌ SeenVector = %v, want %v", seen, want)
	}

	seq, err := store.seq("peer-a", first)
	if err != nil {
		t.Fatal("❌", err)
	}
	if seq != 5 {
		t.Fatalf("❌ SeenSeq = %d, want 5", seq)
	}
	seq, err = store.seq("peer-a", OriginKey{Account: "missing", Device: "device", Gen: 3})
	if err != nil {
		t.Fatal("❌", err)
	}
	if seq != 0 {
		t.Fatalf("❌ missing SeenSeq = %d, want 0", seq)
	}
}

func TestMoveSeenUpStopsAtGap(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	origin := OriginKey{Account: "account-a", Device: "device-a", Gen: 11}
	appendLog(t, log, testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "first"))
	appendLog(t, log, testEvent(t, "peer-a", "account-a", "device-a", 11, 3, "third"))
	log.restart(t)

	seq, err := log.MoveSeenUp("peer-a", origin)
	if err != nil {
		t.Fatal("❌", err)
	}
	if seq != 1 {
		t.Fatalf("❌ MoveSeenUp = %d, want 1", seq)
	}

	appendLog(t, log, testEvent(t, "peer-a", "account-a", "device-a", 11, 2, "second"))
	log.restart(t)
	seq, err = log.MoveSeenUp("peer-a", origin)
	if err != nil {
		t.Fatal("❌", err)
	}
	if seq != 3 {
		t.Fatalf("❌ MoveSeenUp after gap fill = %d, want 3", seq)
	}
}
