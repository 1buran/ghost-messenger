// Package bootstrap coordinates the one-time startup steps after pairing.
package bootstrap

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/types"
)

const (
	syncTimeout     = 5 * time.Minute
	stageDelay      = time.Second
	finalStageDelay = 1500 * time.Millisecond
)

var logger = logging.New("bootstrap")

// Next receives the original contact-sync notifications.
type Next interface {
	ContactsStatus(synced bool)
	ContactsMerged()
	Devices()
}

// Messages drains a newly paired account from the snapshot provider.
type Messages interface {
	SyncAllFor(ctx context.Context, account types.GhostID, provider types.PeerID) (int, error)
}

// StageNotifier reports bootstrap progress to the onboarding timeline.
type StageNotifier interface {
	SyncStage(completed int, detail string)
}

// Notifier waits for the message bootstrap before forwarding the completed
// contact status. The contact syncer remains unaware of message sync.
type Notifier struct {
	next            Next
	messages        Messages
	stages          StageNotifier
	enabled         bool
	stageDelay      time.Duration
	finalStageDelay time.Duration
	once            sync.Once
	done            atomic.Bool
}

// New returns a bootstrap notifier. enabled is set only for the onboarding
// device, where the first contact snapshot has to be followed by history.
func New(next Next, messages Messages, stages StageNotifier, enabled bool) *Notifier {
	return &Notifier{
		next: next, messages: messages, stages: stages, enabled: enabled,
		stageDelay: stageDelay, finalStageDelay: finalStageDelay,
	}
}

// ContactsStatus forwards contact status. Message history is started only by
// SnapshotApplied, so the phases stay ordered: contacts first, history second,
// and the final contact-done notification last.
func (n *Notifier) ContactsStatus(synced bool) {
	if synced {
		// No snapshot hook means there is no message phase to wait for.
		n.done.Store(true)
	}
	n.next.ContactsStatus(synced)
}

// BootstrapDone reports whether polling may leave the onboarding gate. A
// disabled notifier is ready immediately; an enabled one waits for the
// message bootstrap, or for a contact status without a snapshot bootstrap.
func (n *Notifier) BootstrapDone() bool {
	return !n.enabled || n.done.Load()
}

// SnapshotApplied starts the bootstrap from the account and peer that supplied
// the contact snapshot. That connection is known to be active, unlike a DHT
// lookup, and the account is the newly joined one rather than the temporary
// pre-pairing identity still held by the message syncer.
func (n *Notifier) SnapshotApplied(accountID types.GhostID, peer types.PeerID) {
	if !n.enabled || n.messages == nil {
		return
	}
	n.once.Do(func() { n.bootstrap(accountID, peer) })
}

func (n *Notifier) bootstrap(accountID types.GhostID, provider types.PeerID) {
	defer n.done.Store(true)
	staged := n.stage(sse.SyncStagePaired, "paired")
	n.pause(staged, n.stageDelay)
	staged = n.stage(sse.SyncStageContacts, "contacts synced")
	n.pause(staged, n.stageDelay)
	staged = n.stage(sse.SyncStageContactCerts, "device certificates synced")
	n.pause(staged, n.stageDelay)
	n.stage(sse.SyncStageMessages, "syncing messages...")
	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()
	logger.Info("message bootstrap started", "account", accountID, "provider", provider)
	events, err := n.messages.SyncAllFor(ctx, accountID, provider)
	if err != nil {
		logger.Warn("message bootstrap failed", "events", events, "error", err)
	} else {
		logger.Success("message bootstrap complete", "events", events)
	}
	detail := fmt.Sprintf("message history synced (%d events)", events)
	if err != nil {
		detail = "message history sync failed"
	}
	staged = n.stage(sse.SyncStageMessages, detail)
	n.pause(staged, n.stageDelay)
	staged = n.stage(sse.SyncStageDone, "")
	n.pause(staged, n.finalStageDelay)
}

func (n *Notifier) stage(completed int, detail string) bool {
	if n.stages == nil {
		return false
	}
	n.stages.SyncStage(completed, detail)
	return true
}

func (n *Notifier) pause(staged bool, delay time.Duration) {
	if staged && delay > 0 {
		time.Sleep(delay)
	}
}

// ContactsMerged forwards the roster change notification.
func (n *Notifier) ContactsMerged() { n.next.ContactsMerged() }

// Devices asks the settings device list to reload.
func (n *Notifier) Devices() { n.next.Devices() }
