package bootstrap

import (
	"context"
	"errors"
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakeNext struct {
	statuses []bool
}

func (f *fakeNext) ContactsStatus(synced bool) { f.statuses = append(f.statuses, synced) }
func (f *fakeNext) ContactsMerged()            {}
func (f *fakeNext) Devices()                   {}

type fakeMessages struct {
	events int
	err    error
}

func (f fakeMessages) SyncAllFor(context.Context, types.GhostID, types.PeerID) (int, error) {
	return f.events, f.err
}

type fakeStages struct {
	stages []int
}

func (f *fakeStages) SyncStage(completed int, _ string) {
	f.stages = append(f.stages, completed)
}

func TestNotifierBootstrapsBeforeContactsDone(t *testing.T) {
	t.Parallel()

	next := new(fakeNext)
	stages := new(fakeStages)
	notifier := New(next, fakeMessages{events: 7}, stages, true)

	notifier.stageDelay = 0
	notifier.finalStageDelay = 0
	notifier.SnapshotApplied("account-a", "peer-a")
	notifier.ContactsStatus(true)

	if len(stages.stages) != 6 || stages.stages[0] != 1 || stages.stages[len(stages.stages)-1] != 5 {
		t.Fatalf("❌ stages = %v, want 1..5 ending with done", stages.stages)
	}
	if len(next.statuses) != 1 || !next.statuses[0] {
		t.Fatalf("❌ forwarded statuses = %v, want [true]", next.statuses)
	}
}

func TestNotifierKeepsContactsMovingOnBootstrapError(t *testing.T) {
	t.Parallel()

	next := new(fakeNext)
	notifier := New(next, fakeMessages{err: errors.New("sync failed")}, new(fakeStages), true)

	notifier.stageDelay = 0
	notifier.finalStageDelay = 0
	notifier.SnapshotApplied("account-a", "peer-a")
	notifier.ContactsStatus(true)

	if len(next.statuses) != 1 || !next.statuses[0] {
		t.Fatalf("❌ forwarded statuses = %v, want [true]", next.statuses)
	}
}

func TestNotifierSkipsBootstrapWhenDisabled(t *testing.T) {
	t.Parallel()

	next := new(fakeNext)
	stages := new(fakeStages)
	notifier := New(next, fakeMessages{events: 7}, stages, false)

	notifier.stageDelay = 0
	notifier.finalStageDelay = 0
	notifier.SnapshotApplied("account-a", "peer-a")
	notifier.ContactsStatus(true)

	if len(stages.stages) != 0 {
		t.Fatalf("❌ stages = %v, want none", stages.stages)
	}
	if len(next.statuses) != 1 || !next.statuses[0] {
		t.Fatalf("❌ forwarded statuses = %v, want [true]", next.statuses)
	}
}
