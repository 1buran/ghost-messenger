package sweeper

import (
	"fmt"
	"strconv"
	"time"
)

// runtimeStore is the raw runtime key-value store. It is deliberately narrow:
// the service above it owns the key layout and is responsible for cleanup.
type runtimeStore interface {
	SaveRuntime(key string, value []byte) error
	LoadRuntime(key string) ([]byte, bool, error)
	AcquireRuntime(key string, ttl time.Duration) (bool, error)
	DeleteRuntime(key string) error
	DeleteRuntimePrefix(prefix string) error
	HasRuntimePrefix(prefix string) (bool, error)
	ScanRuntime(prefix string, fn func(key, value []byte) bool) error
}

const (
	sweeperLockKey = "sweeper:lock"
	sweeperLockTTL = 5 * time.Minute
)

// Runtime is the base runtime metadata store for background services: it wraps
// runtimeStore with the few operations a service needs.
type Runtime struct {
	store runtimeStore
}

// NewRuntime returns a Runtime backed by store.
func NewRuntime(store runtimeStore) *Runtime {
	return &Runtime{store: store}
}

// Set stores value under key.
func (r *Runtime) Set(key string, value []byte) error {
	if err := r.store.SaveRuntime(key, value); err != nil {
		return fmt.Errorf("failed to save the runtime key %q: %w", key, err)
	}
	return nil
}

// Get returns the value under key and whether the key exists.
func (r *Runtime) Get(key string) ([]byte, bool, error) {
	value, ok, err := r.store.LoadRuntime(key)
	if err != nil {
		return nil, false, fmt.Errorf("failed to load the runtime key %q: %w", key, err)
	}
	return value, ok, nil
}

// HasPrefix reports whether at least one key exists under prefix.
func (r *Runtime) HasPrefix(prefix string) (bool, error) {
	ok, err := r.store.HasRuntimePrefix(prefix)
	if err != nil {
		return false, fmt.Errorf("failed to check the runtime prefix %q: %w", prefix, err)
	}
	return ok, nil
}

// Scan iterates over the keys under prefix. The callback must not retain key or
// value after it returns.
func (r *Runtime) Scan(prefix string, fn func(key, value []byte) bool) error {
	if err := r.store.ScanRuntime(prefix, fn); err != nil {
		return fmt.Errorf("failed to scan the runtime prefix %q: %w", prefix, err)
	}
	return nil
}

// Acquire sets key with ttl unless it already exists.
func (r *Runtime) Acquire(key string, ttl time.Duration) (bool, error) {
	ok, err := r.store.AcquireRuntime(key, ttl)
	if err != nil {
		return false, fmt.Errorf("failed to acquire the runtime key %q: %w", key, err)
	}
	return ok, nil
}

// Release removes key.
func (r *Runtime) Release(key string) error {
	if err := r.store.DeleteRuntime(key); err != nil {
		return fmt.Errorf("failed to delete the runtime key %q: %w", key, err)
	}
	return nil
}

// DeletePrefix removes every key under prefix.
func (r *Runtime) DeletePrefix(prefix string) error {
	if err := r.store.DeleteRuntimePrefix(prefix); err != nil {
		return fmt.Errorf("failed to delete the runtime prefix %q: %w", prefix, err)
	}
	return nil
}

// MarkStarted writes the current time under key unless the key already exists,
// so a repeated request keeps the original start.
func (r *Runtime) MarkStarted(key string) error {
	if _, ok, err := r.Get(key); err != nil {
		return err
	} else if ok {
		return nil
	}

	value := strconv.AppendInt(nil, time.Now().UnixNano(), 10)
	if err := r.Set(key, value); err != nil {
		return fmt.Errorf("failed to mark the runtime start: %w", err)
	}
	return nil
}

// StartedAt returns the start time recorded under key.
func (r *Runtime) StartedAt(key string) (time.Time, bool) {
	value, ok, err := r.Get(key)
	if err != nil || !ok {
		return time.Time{}, false
	}
	ns, err := strconv.ParseInt(string(value), 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(0, ns), true
}

// AcquireLock claims the single sweeper worker.
func (r *Runtime) AcquireLock() (bool, error) {
	ok, err := r.Acquire(sweeperLockKey, sweeperLockTTL)
	if err != nil {
		return false, fmt.Errorf("failed to acquire the sweeper lock: %w", err)
	}
	return ok, nil
}

// ReleaseLock releases the single sweeper worker.
func (r *Runtime) ReleaseLock() error {
	if err := r.Release(sweeperLockKey); err != nil {
		return fmt.Errorf("failed to release the sweeper lock: %w", err)
	}
	return nil
}

// ResetLock drops a lock left by a previous process. The app is the only
// process using the database, so a lock at startup is stale.
func (r *Runtime) ResetLock() error {
	if err := r.ReleaseLock(); err != nil {
		return fmt.Errorf("failed to reset the sweeper lock: %w", err)
	}
	return nil
}
