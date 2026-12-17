//go:build integration

package integration

import (
	"context"
	"sync/atomic"
)

type fakeOnboarding struct {
	active atomic.Bool
}

func newFakeOnboarding() *fakeOnboarding {
	onboarding := &fakeOnboarding{}
	onboarding.active.Store(true)
	return onboarding
}

func (f *fakeOnboarding) Active() bool         { return f.active.Load() }
func (f *fakeOnboarding) Link() string         { return "" }
func (f *fakeOnboarding) CreateAccount() error { f.active.Store(false); return nil }

type fakeSync struct{}

func (fakeSync) Synced() bool                          { return true }
func (fakeSync) RestartRequired() bool                 { return false }
func (fakeSync) RequestContacts(context.Context) error { return nil }
