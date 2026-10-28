// Package sweeper contains the runtime primitives for event-driven background
// services and the rmbot removal sweeper built on them.
package sweeper

import (
	"errors"
	"time"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/types"
)

// logger is the package logger: queue and cleanup failures go to the console
// and to the UI log tab.
var logger = logging.New("sweeper")

// retryDelay is how long a sweep with work left waits before running again.
// The sweeper is not a periodic service: it is started by the removal event or
// by the runtime keys at startup, and stops when no runtime keys are left.
const retryDelay = 15 * time.Second

// Sweep asks the sweeper to run right away: after a rmbot removal has been
// staged, or once at startup when runtime keys from a previous run are found.
type Sweep struct{}

// Retry asks the sweeper to wait before the next attempt.
type Retry struct{}

// roster resolves a bot's address and deletes the stored contact.
type roster interface {
	PeerID(id types.GhostID) types.PeerID
	Delete(id types.GhostID) error
}

// botCmd sends commands to a bot; the chat service owns the protocol messages.
type botCmd interface {
	SendBotStop(peer types.PeerID, to types.GhostID)
}

// Sweeper finishes staged rmbot removals. It keeps asking a bot to stop until
// the bot confirms with UNSUBSCRIBE, then deletes the stored contact. It is
// woken by the removal event and once at startup, retries only while runtime
// keys remain, and stops when the last key is gone. It implements core.Model.
type Sweeper struct {
	queue   *Service
	runtime *Runtime
	roster  roster
	botc    botCmd
}

// NewSweeper returns a Sweeper. All dependencies must be non-nil.
func NewSweeper(queue *Service, runtime *Runtime, roster roster, botc botCmd) (*Sweeper, error) {
	switch {
	case queue == nil:
		return nil, errors.New("queue is nil")
	case runtime == nil:
		return nil, errors.New("runtime is nil")
	case roster == nil:
		return nil, errors.New("roster is nil")
	case botc == nil:
		return nil, errors.New("botc is nil")
	}
	return &Sweeper{queue: queue, runtime: runtime, roster: roster, botc: botc}, nil
}

// Update implements core.Model.
func (s *Sweeper) Update(msg core.Msg) core.Effect {
	switch msg.(type) {
	case Sweep:
		return s.runSweep()
	case Retry:
		return s.runRetry()
	default:
		return nil
	}
}

// runSweep processes the queue under the single sweeper lock. A second Sweep
// returns a Retry instead of running concurrently; the lock lives in the
// database, so no in-process atomics are needed.
func (s *Sweeper) runSweep() core.Effect {
	return func() core.Msg {
		if s.delBotQueueIsEmpty() {
			return nil
		}

		locked, err := s.runtime.AcquireLock()
		if err != nil {
			logger.Fail("failed to acquire the sweeper lock", "error", err)
			return Retry{}
		}
		if !locked {
			// Another sweep holds the lock and drains the queue. Retry in
			// case the lock is stale after a crash and its TTL has expired.
			return Retry{}
		}

		result := s.delBot()
		if err := s.runtime.ReleaseLock(); err != nil {
			logger.Fail("failed to release the sweeper lock", "error", err)
		}
		return result
	}
}

// runRetry waits before asking the sweeper to run again.
func (s *Sweeper) runRetry() core.Effect {
	return func() core.Msg {
		time.Sleep(retryDelay)
		return Sweep{}
	}
}

// delBot processes the first staged rmbot removal and returns the next step:
// Sweep to take the next task, Retry to wait, or nil when nothing is left.
func (s *Sweeper) delBot() core.Msg {
	task, ok, err := s.queue.First()
	if err != nil {
		logger.Fail("failed to load the first rmbot", "error", err)
		return Retry{}
	}
	if !ok {
		return s.dropStaleRuntime()
	}

	if err := s.queue.EnsureRuntime(task.BotID); err != nil {
		logger.Fail("failed to mark the rmbot start", "id", task.BotID, "error", err)
		return Retry{}
	}

	if task.State == StateConfirmed {
		return s.deleteBot(task.BotID)
	}
	return s.sendBotStop(task.BotID)
}

// dropStaleRuntime removes one runtime entry that has no queued task.
func (s *Sweeper) dropStaleRuntime() core.Msg {
	id, ok, err := s.queue.FirstRuntime()
	if err != nil {
		logger.Fail("failed to load the rmbot runtime keys", "error", err)
		return Retry{}
	}
	if !ok {
		return nil
	}
	if err := s.queue.DropRuntime(id); err != nil {
		logger.Fail("failed to drop the stale rmbot runtime keys", "id", id, "error", err)
		return Retry{}
	}
	return Sweep{}
}

// deleteBot removes the stored contact and its runtime entries.
func (s *Sweeper) deleteBot(id types.GhostID) core.Msg {
	started, hasStart := s.queue.StartTime(id)
	if err := s.roster.Delete(id); err != nil {
		logger.Fail("failed to delete the removed contact", "id", id, "error", err)
		return Retry{}
	}
	if err := s.queue.Drop(id); err != nil {
		logger.Fail("failed to drop the rmbot entry", "id", id, "error", err)
		return Retry{}
	}
	if hasStart {
		logger.Success("bot removal finished", "id", id, "took", time.Since(started))
	}
	if err := s.queue.DropRuntime(id); err != nil {
		logger.Fail("failed to drop the rmbot runtime keys", "id", id, "error", err)
		return Retry{}
	}
	return Sweep{}
}

// sendBotStop asks the bot to stop and postpones the next attempt.
func (s *Sweeper) sendBotStop(id types.GhostID) core.Msg {
	peer := s.roster.PeerID(id)
	if peer == "" {
		logger.Warn("failed to find the bot address", "id", id)
		return Retry{}
	}
	s.botc.SendBotStop(peer, id)
	s.queue.BumpRetry(id)
	return Retry{}
}

// delBotQueueIsEmpty reports whether no staged deletion or runtime key is left.
func (s *Sweeper) delBotQueueIsEmpty() bool {
	if _, ok, err := s.queue.First(); err != nil {
		logger.Fail("failed to load the first rmbot", "error", err)
		return false
	} else if ok {
		return false
	}

	has, err := s.queue.HasRuntime()
	if err != nil {
		logger.Fail("failed to check the rmbot runtime keys", "error", err)
		return false
	}
	return !has
}
