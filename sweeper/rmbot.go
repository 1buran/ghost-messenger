package sweeper

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/1buran/ghost-messenger/types"
)

// runtimePrefix is the root of the rmbot keys in the runtime store. One bot has
// runtimePrefix + <ghostID> + ":start" and may grow more suffixes.
const runtimePrefix = "sweeper:rmbot:"

// State is where a staged rmbot removal stands.
type State uint8

const (
	// StatePending means the peer has not confirmed the removal yet.
	StatePending State = iota
	// StateConfirmed means the peer confirmed the removal and its stored data
	// can be deleted.
	StateConfirmed
)

// Repository stores the rmbot removal queue.
type Repository interface {
	// StageRmbot records a pending removal unless the contact already
	// has one.
	StageRmbot(id types.GhostID) error
	// ConfirmRmbot marks a pending removal as confirmed and reports
	// whether the contact has a removal entry.
	ConfirmRmbot(id types.GhostID) (bool, error)
	// RmbotState returns the removal state of the contact.
	RmbotState(id types.GhostID) (State, bool, error)
	// LoadRmbots iterates over every staged rmbot.
	LoadRmbots(fn func(id types.GhostID, state State) bool) error
	// DeleteRmbot drops the removal entry.
	DeleteRmbot(id types.GhostID) error
}

// Task is one staged rmbot removal.
type Task struct {
	// BotID is the contact the rmbot removal belongs to.
	BotID types.GhostID
	State State
}

// Service is the rmbot removal queue. A contact with an entry, pending or
// confirmed, is hidden from the roster until its data is deleted.
type Service struct {
	repo    Repository
	runtime *Runtime
}

// NewService returns a Service backed by repo and the runtime store.
func NewService(repo Repository, runtime *Runtime) *Service {
	return &Service{repo: repo, runtime: runtime}
}

// Stage records a pending removal and signals the sweeper with a runtime key.
// Staging a contact that already has an entry, pending or confirmed, keeps its
// current state and start time.
func (s *Service) Stage(id types.GhostID) error {
	if id == "" {
		return errors.New("failed to stage the rmbot: contact id is empty")
	}

	if err := s.runtime.MarkStarted(startKey(id)); err != nil {
		return fmt.Errorf("failed to signal the sweeper: %w", err)
	}
	if err := s.repo.StageRmbot(id); err != nil {
		// Do not remove the runtime key here: a concurrent request may have
		// staged the same contact already, and a stale key without a task is
		// harmless — the next cold sweep cleans it up.
		return fmt.Errorf("failed to stage the rmbot: %w", err)
	}
	return nil
}

// Pending reports whether the contact has a removal entry, pending or
// confirmed. Such a contact is hidden from the roster.
func (s *Service) Pending(id types.GhostID) bool {
	_, ok, err := s.repo.RmbotState(id)
	if err != nil {
		logger.Fail("failed to load the rmbot state", "id", id, "error", err)
		return false
	}
	return ok
}

// Confirm marks a pending removal as confirmed by the peer. It is a no-op for
// a contact without a removal entry and reports whether one was found.
func (s *Service) Confirm(id types.GhostID) bool {
	ok, err := s.repo.ConfirmRmbot(id)
	if err != nil {
		logger.Fail("failed to confirm the rmbot", "id", id, "error", err)
		return false
	}
	return ok
}

// First returns the first staged rmbot removal.
func (s *Service) First() (Task, bool, error) {
	var task Task
	found := false
	err := s.repo.LoadRmbots(func(id types.GhostID, state State) bool {
		task = Task{BotID: id, State: state}
		found = true
		return false
	})
	if err != nil {
		return Task{}, false, fmt.Errorf("failed to load the first rmbot: %w", err)
	}
	return task, found, nil
}

// Drop deletes the removal entry after the contact data is gone.
func (s *Service) Drop(id types.GhostID) error {
	if err := s.repo.DeleteRmbot(id); err != nil {
		return fmt.Errorf("failed to drop the rmbot: %w", err)
	}
	return nil
}

// HasRuntime reports whether any staged removal has a runtime entry.
func (s *Service) HasRuntime() (bool, error) {
	ok, err := s.runtime.HasPrefix(runtimePrefix)
	if err != nil {
		return false, fmt.Errorf("failed to check the rmbot runtime keys: %w", err)
	}
	return ok, nil
}

// FirstRuntime returns the first contact that still has a runtime entry.
func (s *Service) FirstRuntime() (types.GhostID, bool, error) {
	var id types.GhostID
	found := false

	err := s.runtime.Scan(runtimePrefix, func(key, _ []byte) bool {
		rest, ok := bytes.CutPrefix(key, []byte(runtimePrefix))
		if !ok {
			return true
		}
		raw, _, ok := bytes.Cut(rest, []byte(":"))
		if !ok || len(raw) == 0 {
			return true
		}
		id = types.GhostID(raw)
		found = true
		return false
	})
	if err != nil {
		return "", false, fmt.Errorf("failed to scan the rmbot runtime keys: %w", err)
	}
	return id, found, nil
}

// EnsureRuntime writes a start time for a staged removal that has no runtime
// entry, so a task that predates its runtime key still has a trigger.
func (s *Service) EnsureRuntime(id types.GhostID) error {
	if err := s.runtime.MarkStarted(startKey(id)); err != nil {
		return fmt.Errorf("failed to mark the rmbot start: %w", err)
	}
	return nil
}

// StartTime returns the start time of the removal from its runtime entry.
func (s *Service) StartTime(id types.GhostID) (time.Time, bool) {
	return s.runtime.StartedAt(startKey(id))
}

// DropRuntime removes every runtime key of the rmbot removal.
func (s *Service) DropRuntime(id types.GhostID) error {
	if err := s.runtime.DeletePrefix(botPrefix(id)); err != nil {
		return fmt.Errorf("failed to delete the rmbot runtime keys: %w", err)
	}
	return nil
}

// BumpRetry increments and returns the number of attempts for the contact.
func (s *Service) BumpRetry(id types.GhostID) int {
	key := botPrefix(id) + "retry"

	attempts := 1
	if value, ok, err := s.runtime.Get(key); err == nil && ok {
		if n, err := strconv.Atoi(string(value)); err == nil {
			attempts = n + 1
		}
	}

	if err := s.runtime.Set(key, strconv.AppendInt(nil, int64(attempts), 10)); err != nil {
		logger.Fail("failed to save the rmbot retry count", "id", id, "error", err)
	}
	return attempts
}

func startKey(id types.GhostID) string {
	return botPrefix(id) + "start"
}

func botPrefix(id types.GhostID) string {
	return runtimePrefix + string(id) + ":"
}
