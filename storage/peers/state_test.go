package peers

import (
	"slices"
	"testing"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/storage/specs"
	"github.com/1buran/ghost-messenger/types"
)

func TestMergeContactStateProjectsAndKeepsDeletionState(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	record := contacts.Record{
		ID:         "contact-1",
		Alias:      "Alice",
		Node:       "peer-1",
		AccountPub: []byte("pub-1"),
		Tags:       []string{"work"},
	}
	first := contacts.State{Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 10}
	if got, changed, err := repo.MergeContactState(first); err != nil || !changed || got.UpdatedAt != 10 {
		t.Fatalf("❌ first merge = (%+v, %v, %v)", got, changed, err)
	}
	if !repo.Exists(record.ID) {
		t.Fatal("❌ merged contact is not projected")
	}
	if got := repo.Alias(record.ID); got != "Alice" {
		t.Fatalf("❌ Alias = %q, want Alice", got)
	}
	if tags, err := repo.LoadTags(record.ID); err != nil || !slices.Equal(tags, []string{"work"}) {
		t.Fatalf("❌ tags = (%v, %v)", tags, err)
	}
	state, ok, err := repo.LoadContactState(record.ID)
	if err != nil || !ok {
		t.Fatalf("❌ LoadContactState = (_, %v, %v), want state", ok, err)
	}
	if state.Record.Alias != record.Alias || state.Record.Node != record.Node ||
		!slices.Equal(state.Record.AccountPub, record.AccountPub) ||
		!slices.Equal(state.Record.Tags, record.Tags) {
		t.Fatalf("❌ reconstructed state = %+v, want %+v", state.Record, record)
	}

	older := first
	older.Record.Alias = "Old"
	older.UpdatedAt = 9
	if _, changed, err := repo.MergeContactState(older); err != nil || changed {
		t.Fatalf("❌ older merge changed=%v err=%v, want false", changed, err)
	}
	if got := repo.Alias(record.ID); got != "Alice" {
		t.Fatalf("❌ an older state replaced the alias: %q", got)
	}

	deleted := contacts.State{Record: record, Operation: contacts.OperationDelete, UpdatedAt: 11}
	if _, changed, err := repo.MergeContactState(deleted); err != nil || !changed {
		t.Fatalf("❌ delete merge = (%v, %v), want changed", changed, err)
	}
	if repo.Exists(record.ID) {
		t.Fatal("❌ deleted contact is still projected")
	}
	state, ok, err = repo.LoadContactState(record.ID)
	if err != nil || !ok || !state.Deleted() {
		t.Fatalf("❌ deleted state = (%v, %v, %v), want loaded deleted state", state, ok, err)
	}
	states, err := repo.LoadContactStates()
	if err != nil || len(states) != 1 || !states[0].Deleted() {
		t.Fatalf("❌ LoadContactStates = (%v, %v)", states, err)
	}
}

func TestMergeContactStateReplacesTags(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	record := contacts.Record{
		ID:         "contact-2",
		Alias:      "Bob",
		Node:       "peer-2",
		AccountPub: []byte("pub-2"),
		Tags:       []string{"old", "removed"},
	}
	if _, _, err := repo.MergeContactState(contacts.State{
		Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 1,
	}); err != nil {
		t.Fatal("❌", err)
	}
	record.Tags = []string{"new"}
	if _, _, err := repo.MergeContactState(contacts.State{
		Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 2,
	}); err != nil {
		t.Fatal("❌", err)
	}
	tags, err := repo.LoadTags(record.ID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !slices.Equal(tags, []string{"new"}) {
		t.Fatalf("❌ tags = %v, want [new]", tags)
	}
}

func TestLoadContactStatesSorts(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	for _, id := range []types.GhostID{"contact-b", "contact-a"} {
		if _, _, err := repo.MergeContactState(contacts.State{
			Record:    contacts.Record{ID: id, Node: "peer", AccountPub: []byte("pub")},
			Operation: contacts.OperationUpdate,
			UpdatedAt: 1,
		}); err != nil {
			t.Fatal("❌", err)
		}
	}
	states, err := repo.LoadContactStates()
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(states) != 2 || states[0].Record.ID != "contact-a" || states[1].Record.ID != "contact-b" {
		t.Fatalf("❌ states = %+v, want sorted contact-a, contact-b", states)
	}
}

func TestContactStateKeepsBotAndIgnoresStateTag(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	record := contacts.Record{
		ID:         "contact-3",
		Alias:      "Bot",
		Node:       "peer-3",
		AccountPub: []byte("pub-3"),
		Bot:        true,
		Tags:       []string{"state", "other"},
	}
	if _, _, err := repo.MergeContactState(contacts.State{
		Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 20,
	}); err != nil {
		t.Fatal("❌", err)
	}
	states, err := repo.LoadContactStates()
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(states) != 1 || states[0].Record.ID != record.ID {
		t.Fatalf("❌ states = %+v, want only %s", states, record.ID)
	}
	if !states[0].Record.Bot {
		t.Fatal("❌ bot flag was lost")
	}

	if _, _, err := repo.MergeContactState(contacts.State{
		Record: record, Operation: contacts.OperationDelete, UpdatedAt: 21,
	}); err != nil {
		t.Fatal("❌", err)
	}
	state, ok, err := repo.LoadContactState(record.ID)
	if err != nil || !ok || !state.Deleted() {
		t.Fatalf("❌ deleted state = (%+v, %v, %v), want loaded deleted state", state, ok, err)
	}
	if !state.Record.Bot {
		t.Fatal("❌ deleted contact lost the bot flag")
	}
	if repo.Exists(record.ID) {
		t.Fatal("❌ deleted contact still has a peer projection")
	}
}

func TestDeleteRemovesContactState(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	record := contacts.Record{ID: "contact-4", Node: "peer-4", AccountPub: []byte("pub-4")}
	if _, _, err := repo.MergeContactState(contacts.State{
		Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 1,
	}); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Delete(record.ID); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok, err := repo.LoadContactState(record.ID); err != nil || ok {
		t.Fatalf("❌ LoadContactState after Delete = (%v, %v), want missing", ok, err)
	}
}

func TestMergeContactStateCarriesSpec(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	record := contacts.Record{
		ID:         "contact-spec",
		Alias:      "Bot",
		Node:       "peer-spec",
		AccountPub: []byte("pub-spec"),
		Bot:        true,
		Spec:       []byte("U1BFQw=="),
	}
	if _, _, err := repo.MergeContactState(contacts.State{
		Record: record, Operation: contacts.OperationUpdate, UpdatedAt: 1,
	}); err != nil {
		t.Fatal("❌", err)
	}
	state, ok, err := repo.LoadContactState(record.ID)
	if err != nil || !ok {
		t.Fatalf("❌ LoadContactState = (_, %v, %v)", ok, err)
	}
	if !slices.Equal(state.Record.Spec, record.Spec) {
		t.Fatalf("❌ spec = %q, want %q", state.Record.Spec, record.Spec)
	}
	if got, err := specs.New(repo.db).Load(record.ID); err != nil || !slices.Equal(got, record.Spec) {
		t.Fatalf("❌ stored spec = (%q, %v), want %q", got, err, record.Spec)
	}

	updated := record
	updated.Alias = "Renamed"
	updated.Spec = nil
	if _, _, err := repo.MergeContactState(contacts.State{
		Record: updated, Operation: contacts.OperationUpdate, UpdatedAt: 2,
	}); err != nil {
		t.Fatal("❌", err)
	}
	state, ok, err = repo.LoadContactState(record.ID)
	if err != nil || !ok {
		t.Fatalf("❌ LoadContactState after update = (_, %v, %v)", ok, err)
	}
	if !slices.Equal(state.Record.Spec, record.Spec) {
		t.Fatalf("❌ spec after update = %q, want preserved %q", state.Record.Spec, record.Spec)
	}
	if got, err := specs.New(repo.db).Load(record.ID); err != nil || !slices.Equal(got, record.Spec) {
		t.Fatalf("❌ stored spec after update = (%q, %v), want %q", got, err, record.Spec)
	}
}
