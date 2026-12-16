//go:build integration

package integration

import (
	"context"
	"sync/atomic"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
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

type fakeQuick struct{}

func (fakeQuick) QuickReactions() []domain.Reaction { return domain.QuickReactions }

type fakeSync struct{}

func (fakeSync) Synced() bool                          { return true }
func (fakeSync) RestartRequired() bool                 { return false }
func (fakeSync) RequestContacts(context.Context) error { return nil }

type fakeDeviceStore struct{}

func (fakeDeviceStore) LoadDevices(func(types.PeerID, *protocol.GhostDeviceCert) bool) error {
	return nil
}
