package sweeper

import (
	"errors"
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakeRepo struct {
	states  map[types.GhostID]State
	loadErr error
	dropped []types.GhostID
	staged  []types.GhostID
}

func (f *fakeRepo) init() {
	if f.states == nil {
		f.states = make(map[types.GhostID]State)
	}
}

func (f *fakeRepo) StageRmbot(id types.GhostID) error {
	f.init()
	f.staged = append(f.staged, id)
	if _, ok := f.states[id]; !ok {
		f.states[id] = StatePending
	}
	return nil
}

func (f *fakeRepo) ConfirmRmbot(id types.GhostID) (bool, error) {
	f.init()
	if _, ok := f.states[id]; !ok {
		return false, nil
	}
	f.states[id] = StateConfirmed
	return true, nil
}

func (f *fakeRepo) RmbotState(id types.GhostID) (State, bool, error) {
	f.init()
	state, ok := f.states[id]
	return state, ok, nil
}

func (f *fakeRepo) LoadRmbots(fn func(id types.GhostID, state State) bool) error {
	if f.loadErr != nil {
		return f.loadErr
	}
	for id, state := range f.states {
		if !fn(id, state) {
			break
		}
	}
	return nil
}

func (f *fakeRepo) DeleteRmbot(id types.GhostID) error {
	f.init()
	delete(f.states, id)
	f.dropped = append(f.dropped, id)
	return nil
}

func TestServiceStageConfirmAndDrop(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	runtime := newFakeRuntime()
	svc := NewService(repo, NewRuntime(runtime))

	if err := svc.Stage(""); err == nil {
		t.Fatal("❌ Stage(empty) error = nil")
	}
	if _, ok := runtime.keys[startKey("ghost-1")]; ok {
		t.Fatal("❌ Stage(empty) wrote a runtime key")
	}

	if err := svc.Stage("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	start, ok := runtime.keys[startKey("ghost-1")]
	if !ok || start == "" {
		t.Fatal("❌ Stage did not write the runtime start key")
	}
	if !svc.Pending("ghost-1") {
		t.Fatal("❌ Pending = false after Stage")
	}

	// Staging the same contact again keeps the original start time.
	if err := svc.Stage("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if got := runtime.keys[startKey("ghost-1")]; got != start {
		t.Fatalf("❌ start time changed from %q to %q", start, got)
	}

	if !svc.Confirm("ghost-1") {
		t.Fatal("❌ Confirm = false, want true")
	}
	if got := repo.states["ghost-1"]; got != StateConfirmed {
		t.Fatalf("❌ state = %v, want confirmed", got)
	}
	if svc.Confirm("missing") {
		t.Fatal("❌ Confirm = true for a contact without an entry")
	}

	task, found, err := svc.First()
	if err != nil {
		t.Fatal("❌", err)
	}
	if !found || task.BotID != "ghost-1" || task.State != StateConfirmed {
		t.Fatalf("❌ First = (%+v, %v), want one confirmed ghost-1", task, found)
	}

	if err := svc.Drop("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if svc.Pending("ghost-1") {
		t.Fatal("❌ Pending = true after Drop")
	}
}

func TestServiceRuntimeKeys(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	runtime := newFakeRuntime()
	svc := NewService(repo, NewRuntime(runtime))

	if has, err := svc.HasRuntime(); err != nil || has {
		t.Fatalf("❌ HasRuntime = (%v, %v), want (false, nil)", has, err)
	}
	if err := svc.Stage("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := svc.Stage("ghost-2"); err != nil {
		t.Fatal("❌", err)
	}
	// A future key under the same bot prefix must still parse to the bot id.
	if err := runtime.SaveRuntime(botPrefix("ghost-1")+"stats", []byte("x")); err != nil {
		t.Fatal("❌", err)
	}

	id, ok, err := svc.FirstRuntime()
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || (id != "ghost-1" && id != "ghost-2") {
		t.Fatalf("❌ FirstRuntime = (%q, %v), want ghost-1 or ghost-2", id, ok)
	}

	if started, ok := svc.StartTime("ghost-1"); !ok || started.IsZero() {
		t.Fatal("❌ StartTime did not return the recorded time")
	}

	if err := svc.DropRuntime("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if has, err := svc.HasRuntime(); err != nil || !has {
		t.Fatalf("❌ HasRuntime = (%v, %v), want (true, nil) after dropping one", has, err)
	}
	if err := svc.DropRuntime("ghost-2"); err != nil {
		t.Fatal("❌", err)
	}
	if has, err := svc.HasRuntime(); err != nil || has {
		t.Fatalf("❌ HasRuntime = (%v, %v), want (false, nil) after dropping all", has, err)
	}

	// EnsureRuntime restores a missing trigger for a staged contact.
	if err := svc.EnsureRuntime("ghost-3"); err != nil {
		t.Fatal("❌", err)
	}
	if started, ok := svc.StartTime("ghost-3"); !ok || started.IsZero() {
		t.Fatal("❌ StartTime did not return the ensured time")
	}
	if id, ok, err := svc.FirstRuntime(); err != nil || !ok || id != "ghost-3" {
		t.Fatalf("❌ FirstRuntime = (%q, %v, %v), want (ghost-3, true, nil)", id, ok, err)
	}
}

func TestServiceFirstFailure(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeRepo{loadErr: errors.New("boom")}, NewRuntime(newFakeRuntime()))

	if _, _, err := svc.First(); err == nil {
		t.Fatal("❌ First error = nil")
	}
}
