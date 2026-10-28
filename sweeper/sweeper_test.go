package sweeper

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/1buran/ghost-messenger/types"
)

type fakeRoster struct {
	peer    types.PeerID
	deleted []types.GhostID
	err     error
}

func (f *fakeRoster) PeerID(types.GhostID) types.PeerID { return f.peer }

func (f *fakeRoster) Delete(id types.GhostID) error {
	f.deleted = append(f.deleted, id)
	return f.err
}

type fakeStop struct {
	peers []types.PeerID
	ids   []types.GhostID
}

func (f *fakeStop) SendBotStop(peer types.PeerID, to types.GhostID) {
	f.peers = append(f.peers, peer)
	f.ids = append(f.ids, to)
}

func newTestSweeper(t *testing.T) (*Sweeper, *Service, *fakeRepo, *fakeRuntime, *fakeRoster, *fakeStop) {
	t.Helper()

	repo := &fakeRepo{}
	store := newFakeRuntime()
	runtime := NewRuntime(store)
	roster := &fakeRoster{peer: "peer-1"}
	stop := &fakeStop{}

	svc := NewService(repo, runtime)
	sweeper, err := NewSweeper(svc, runtime, roster, stop)
	if err != nil {
		t.Fatal("❌", err)
	}
	return sweeper, svc, repo, store, roster, stop
}

func TestSweeperSendsStopForPending(t *testing.T) {
	t.Parallel()

	sweeper, svc, _, runtime, roster, stop := newTestSweeper(t)
	if err := svc.Stage("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	sweeper.delBot()
	if sweeper.delBotQueueIsEmpty() {
		t.Fatal("❌ delBotQueueIsEmpty = true, want a retry while the removal is pending")
	}

	if len(stop.peers) != 1 || stop.peers[0] != "peer-1" || stop.ids[0] != "ghost-1" {
		t.Fatalf("❌ SendBotStop(%v, %v), want (peer-1, ghost-1)", stop.peers, stop.ids)
	}
	if len(roster.deleted) != 0 {
		t.Fatalf("❌ Delete(%v) before confirmation", roster.deleted)
	}
	if _, ok := runtime.keys[startKey("ghost-1")]; !ok {
		t.Fatal("❌ the runtime key was removed while the removal is pending")
	}
	if got := runtime.keys[botPrefix("ghost-1")+"retry"]; got != "1" {
		t.Fatalf("❌ retry count = %q, want 1", got)
	}
}

func TestSweeperSchedulesRetryForPending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sweeper, svc, _, _, _, _ := newTestSweeper(t)
		if err := svc.Stage("ghost-1"); err != nil {
			t.Fatal("❌", err)
		}

		eff := sweeper.Update(Sweep{})
		if eff == nil {
			t.Fatal("❌ expected an effect")
		}
		if _, ok := eff().(Retry); !ok {
			t.Fatal("❌ the sweeper did not schedule a retry")
		}

		retry := sweeper.Update(Retry{})
		if retry == nil {
			t.Fatal("❌ expected a retry effect")
		}
		if _, ok := retry().(Sweep); !ok {
			t.Fatal("❌ the retry did not schedule the next sweep")
		}
	})
}

func TestSweeperCleansConfirmed(t *testing.T) {
	t.Parallel()

	sweeper, svc, repo, runtime, roster, stop := newTestSweeper(t)
	if err := svc.Stage("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if !svc.Confirm("ghost-1") {
		t.Fatal("❌ Confirm = false")
	}

	eff := sweeper.Update(Sweep{})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if _, ok := eff().(Sweep); !ok {
		t.Fatal("❌ the sweeper did not ask for the next task")
	}
	if _, ok := runtime.keys[sweeperLockKey]; ok {
		t.Fatal("❌ the sweeper lock survived the sweep")
	}

	next := sweeper.Update(Sweep{})
	if next == nil {
		t.Fatal("❌ expected an effect for the empty queue")
	}
	if msg := next(); msg != nil {
		t.Fatalf("❌ empty queue effect returned %T, want nil", msg)
	}

	if len(roster.deleted) != 1 || roster.deleted[0] != "ghost-1" {
		t.Fatalf("❌ Delete = %v, want [ghost-1]", roster.deleted)
	}
	if len(repo.dropped) != 1 || repo.dropped[0] != "ghost-1" {
		t.Fatalf("❌ Drop = %v, want [ghost-1]", repo.dropped)
	}
	if _, ok := runtime.keys[startKey("ghost-1")]; ok {
		t.Fatal("❌ the runtime key survived a finished removal")
	}
	if len(stop.peers) != 0 {
		t.Fatalf("❌ SendBotStop(%v) after confirmation", stop.peers)
	}
}

func TestSweeperKeepsEntryWhenDeleteFails(t *testing.T) {
	t.Parallel()

	sweeper, svc, repo, runtime, roster, _ := newTestSweeper(t)
	roster.err = errors.New("storage failed")
	if err := svc.Stage("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if !svc.Confirm("ghost-1") {
		t.Fatal("❌ Confirm = false")
	}

	eff := sweeper.Update(Sweep{})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if _, ok := eff().(Retry); !ok {
		t.Fatal("❌ the sweeper did not schedule a retry after a failed delete")
	}
	if _, ok := runtime.keys[sweeperLockKey]; ok {
		t.Fatal("❌ the sweeper lock survived a failed delete")
	}
	if len(repo.dropped) != 0 {
		t.Fatalf("❌ Drop = %v, want the entry kept for a retry", repo.dropped)
	}
	if _, ok := runtime.keys[startKey("ghost-1")]; !ok {
		t.Fatal("❌ the runtime key was removed after a failed delete")
	}
}

func TestSweeperCleansStaleRuntime(t *testing.T) {
	t.Parallel()

	sweeper, _, _, runtime, _, _ := newTestSweeper(t)
	if err := runtime.SaveRuntime(startKey("ghost-1"), []byte("1")); err != nil {
		t.Fatal("❌", err)
	}

	sweeper.delBot()
	if !sweeper.delBotQueueIsEmpty() {
		t.Fatal("❌ delBotQueueIsEmpty = false, want the stale runtime key cleaned and the sweep finished")
	}
	if len(runtime.keys) != 0 {
		t.Fatalf("❌ runtime keys = %v, want none", runtime.keys)
	}
}

func TestSweeperWithoutRuntimeDoesNotRun(t *testing.T) {
	t.Parallel()

	sweeper, _, _, _, roster, stop := newTestSweeper(t)

	sweeper.delBot()
	if !sweeper.delBotQueueIsEmpty() {
		t.Fatal("❌ delBotQueueIsEmpty = false without runtime keys")
	}
	if len(roster.deleted) != 0 || len(stop.peers) != 0 {
		t.Fatalf("❌ the sweeper ran without runtime keys: deleted=%v stopped=%v", roster.deleted, stop.peers)
	}
}

func TestSweeperEffectStopsWithoutWork(t *testing.T) {
	t.Parallel()

	sweeper, _, _, _, roster, stop := newTestSweeper(t)

	eff := sweeper.Update(Sweep{})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if msg := eff(); msg != nil {
		t.Fatalf("❌ effect returned %T, want nil without work", msg)
	}
	if len(roster.deleted) != 0 || len(stop.peers) != 0 {
		t.Fatalf("❌ the sweeper ran without work: deleted=%v stopped=%v", roster.deleted, stop.peers)
	}
}

func TestSweeperIgnoresOtherMessages(t *testing.T) {
	t.Parallel()

	sweeper, _, _, _, _, _ := newTestSweeper(t)

	if eff := sweeper.Update("not a sweep"); eff != nil {
		t.Fatal("❌ expected no effect for a non-sweep message")
	}
	if eff := sweeper.Update(Sweep{}); eff == nil {
		t.Fatal("❌ expected an effect for a sweep")
	}
}

func TestNewSweeperRejectsNilDependencies(t *testing.T) {
	t.Parallel()

	runtime := NewRuntime(newFakeRuntime())
	queue := NewService(&fakeRepo{}, runtime)
	if _, err := NewSweeper(nil, runtime, &fakeRoster{}, &fakeStop{}); err == nil {
		t.Fatal("❌ NewSweeper(nil queue) succeeded")
	}
	if _, err := NewSweeper(queue, nil, &fakeRoster{}, &fakeStop{}); err == nil {
		t.Fatal("❌ NewSweeper(nil runtime) succeeded")
	}
	if _, err := NewSweeper(queue, runtime, nil, &fakeStop{}); err == nil {
		t.Fatal("❌ NewSweeper(nil roster) succeeded")
	}
	if _, err := NewSweeper(queue, runtime, &fakeRoster{}, nil); err == nil {
		t.Fatal("❌ NewSweeper(nil botc) succeeded")
	}
}

func TestSweeperSkipsWhenLocked(t *testing.T) {
	t.Parallel()

	sweeper, svc, _, runtime, roster, stop := newTestSweeper(t)
	if err := svc.Stage("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	locked, err := sweeper.runtime.AcquireLock()
	if err != nil || !locked {
		t.Fatalf("❌ AcquireLock = (%v, %v), want (true, nil)", locked, err)
	}

	eff := sweeper.Update(Sweep{})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if _, ok := eff().(Retry); !ok {
		t.Fatal("❌ the sweeper did not postpone the sweep while the lock is held")
	}
	if len(roster.deleted) != 0 || len(stop.peers) != 0 {
		t.Fatalf("❌ the sweeper ran under a held lock: deleted=%v stopped=%v", roster.deleted, stop.peers)
	}
	if _, ok := runtime.keys[sweeperLockKey]; !ok {
		t.Fatal("❌ the sweeper lock was released by the skipping sweep")
	}
}

func TestSweeperProcessesOneTaskPerSweep(t *testing.T) {
	t.Parallel()

	sweeper, svc, repo, _, roster, _ := newTestSweeper(t)
	for _, id := range []types.GhostID{"ghost-1", "ghost-2"} {
		if err := svc.Stage(id); err != nil {
			t.Fatal("❌", err)
		}
		if !svc.Confirm(id) {
			t.Fatalf("❌ Confirm(%s) = false", id)
		}
	}

	first := sweeper.Update(Sweep{})
	if first == nil {
		t.Fatal("❌ expected the first effect")
	}
	if _, ok := first().(Sweep); !ok {
		t.Fatal("❌ the first sweep did not ask for the next task")
	}
	if len(roster.deleted) != 1 || len(repo.dropped) != 1 {
		t.Fatalf("❌ after one sweep deleted=%v dropped=%v, want one each", roster.deleted, repo.dropped)
	}

	second := sweeper.Update(Sweep{})
	if second == nil {
		t.Fatal("❌ expected the second effect")
	}
	if _, ok := second().(Sweep); !ok {
		t.Fatal("❌ the second sweep did not ask for the next task")
	}
	if len(roster.deleted) != 2 || len(repo.dropped) != 2 {
		t.Fatalf("❌ after two sweeps deleted=%v dropped=%v, want two each", roster.deleted, repo.dropped)
	}

	last := sweeper.Update(Sweep{})
	if last == nil {
		t.Fatal("❌ expected the final effect")
	}
	if msg := last(); msg != nil {
		t.Fatalf("❌ the final sweep returned %T, want nil", msg)
	}
}
