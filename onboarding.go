package ghost

import (
	"errors"
	"fmt"
	"sync"
)

const (
	onboardingPendingKey = "onboarding:pending"
	onboardingDoneKey    = "onboarding:done"
)

type onboardingFlagStore interface {
	LoadRuntime(key string) ([]byte, bool, error)
}

type onboardingRuntimeStore interface {
	SaveRuntime(key string, value []byte) error
	DeleteRuntime(key string) error
}

type onboardingJoiner interface {
	StartJoin(name string) (string, error)
}

// onboardingState owns the first-launch choice and the join link shown while
// the temporary local identity is waiting for the master.
type onboardingState struct {
	mu     sync.Mutex
	active bool
	store  onboardingRuntimeStore
	joiner onboardingJoiner
	name   string
	link   string
}

func newOnboardingState(
	active bool,
	store onboardingRuntimeStore,
	joiner onboardingJoiner,
	name string,
) *onboardingState {
	return &onboardingState{
		active: active,
		store:  store,
		joiner: joiner,
		name:   name,
	}
}

func onboardingFlag(store onboardingFlagStore, key string) (bool, error) {
	value, ok, err := store.LoadRuntime(key)
	if err != nil {
		return false, fmt.Errorf("failed to load onboarding marker: %w", err)
	}
	return ok && len(value) > 0, nil
}

// onboardingRequired says whether this launch starts with the first-launch
// screen: a key created at this launch, or a master that has not confirmed the
// first-launch choice yet. Existing installs and joined devices skip it.
func onboardingRequired(newDevice, pending, done, master bool) bool {
	return master && (newDevice || (pending && !done))
}

// Active reports whether the first-launch screen must be shown.
func (o *onboardingState) Active() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.active
}

// Link returns the current join link, if the device has already started a join.
func (o *onboardingState) Link() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.link
}

// CreateAccount keeps the temporary self-signed account and completes
// onboarding in the running process.
func (o *onboardingState) CreateAccount() error {
	o.mu.Lock()
	active := o.active
	store := o.store
	o.mu.Unlock()

	if !active {
		return errors.New("onboarding is not active")
	}
	if store == nil {
		return errors.New("onboarding store is nil")
	}
	if err := store.SaveRuntime(onboardingDoneKey, []byte{1}); err != nil {
		return fmt.Errorf("failed to save onboarding completion: %w", err)
	}
	if err := store.DeleteRuntime(onboardingPendingKey); err != nil {
		logger.Warn("failed to clear onboarding marker", "error", err)
	}

	o.mu.Lock()
	o.active = false
	o.link = ""
	o.mu.Unlock()
	return nil
}

// StartJoin creates a new join link and keeps it for the QR endpoint.
func (o *onboardingState) StartJoin() (string, error) {
	o.mu.Lock()
	active := o.active
	joiner := o.joiner
	name := o.name
	o.mu.Unlock()

	if !active || joiner == nil {
		return "", errors.New("onboarding is not active")
	}
	link, err := joiner.StartJoin(name)
	if err != nil {
		return "", err
	}

	o.mu.Lock()
	o.link = link
	o.mu.Unlock()
	return link, nil
}
