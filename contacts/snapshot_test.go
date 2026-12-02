package contacts

import (
	"slices"
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

func TestSnapshotReturnsCompleteSortedRecords(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	repo.peers = []struct {
		id    types.GhostID
		alias string
		bot   bool
	}{
		{id: "ghost-b", alias: "Bob", bot: true},
		{id: "ghost-a", alias: "Alice"},
	}
	repo.nodeByID = map[types.GhostID]types.PeerID{
		"ghost-a": "peer-a",
		"ghost-b": "peer-b",
	}
	repo.accountPubs = map[types.GhostID][]byte{
		"ghost-a": []byte("pub-a"),
		"ghost-b": []byte("pub-b"),
	}
	repo.tags = map[types.GhostID][]string{
		"ghost-a": {"work", "friend"},
		"ghost-b": {"bot"},
	}

	records, err := svc.Snapshot()
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(records) != 2 {
		t.Fatalf("❌ Snapshot() returned %d records, want 2", len(records))
	}
	if records[0].ID != "ghost-a" || records[1].ID != "ghost-b" {
		t.Fatalf("❌ Snapshot() order = %q, %q, want ghost-a, ghost-b", records[0].ID, records[1].ID)
	}
	if records[0].Node != "peer-a" || !slices.Equal(records[0].AccountPub, []byte("pub-a")) {
		t.Fatalf("❌ record a = %+v", records[0])
	}
	if !slices.Equal(records[0].Tags, []string{"work", "friend"}) {
		t.Fatalf("❌ record a tags = %v", records[0].Tags)
	}
	if !records[1].Bot {
		t.Fatal("❌ record b lost the bot flag")
	}
}

func TestApplySnapshotReplacesContactState(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	first := Record{
		ID:         "ghost-2",
		Alias:      "Bob",
		Node:       "peer-2",
		AccountPub: []byte("pub-2"),
		Bot:        true,
		Tags:       []string{"work", "friend"},
	}
	if err := svc.ApplySnapshot([]Record{first}); err != nil {
		t.Fatal("❌", err)
	}
	if !repo.saved["ghost-2"] || repo.nodeByID["ghost-2"] != "peer-2" {
		t.Fatalf("❌ contact was not saved: %+v", repo)
	}
	if repo.savedAlias != "ghost-2" || repo.aliasVal != "Bob" {
		t.Fatalf("❌ alias = %q/%q, want Bob", repo.savedAlias, repo.aliasVal)
	}
	if !slices.Equal(repo.accountPubs["ghost-2"], []byte("pub-2")) {
		t.Fatalf("❌ account pub = %x", repo.accountPubs["ghost-2"])
	}
	if !slices.Equal(repo.tags["ghost-2"], []string{"work", "friend"}) {
		t.Fatalf("❌ tags = %v", repo.tags["ghost-2"])
	}

	second := Record{
		ID:         "ghost-2",
		Alias:      "Robert",
		Node:       "peer-3",
		AccountPub: []byte("pub-2"),
		Tags:       []string{"home"},
	}
	if err := svc.ApplySnapshot([]Record{second}); err != nil {
		t.Fatal("❌", err)
	}
	if repo.savedBot {
		t.Fatal("❌ a cleared bot flag survived the snapshot")
	}
	if repo.nodeByID["ghost-2"] != "peer-3" || repo.aliasVal != "Robert" {
		t.Fatalf("❌ updated contact = %+v", repo.nodeByID["ghost-2"])
	}
	if !slices.Equal(repo.tags["ghost-2"], []string{"home"}) {
		t.Fatalf("❌ tags after replacement = %v", repo.tags["ghost-2"])
	}
}

func TestApplySnapshotRejectsInvalidRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		record Record
	}{
		{name: "empty id", record: Record{Node: "peer-1", AccountPub: []byte("pub")}},
		{name: "missing node", record: Record{ID: "ghost-1", AccountPub: []byte("pub")}},
		{name: "missing account pub", record: Record{ID: "ghost-1", Node: "peer-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, _ := newTestService()
			if err := svc.ApplySnapshot([]Record{tt.record}); err == nil {
				t.Fatal("❌ ApplySnapshot accepted an invalid record")
			}
		})
	}

	svc, _ := newTestService()
	record := Record{ID: "ghost-1", Node: "peer-1", AccountPub: []byte("pub")}
	if err := svc.ApplySnapshot([]Record{record, record}); err == nil {
		t.Fatal("❌ ApplySnapshot accepted a duplicate contact")
	}
}
