package messages

import (
	"errors"
	"time"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/presence"
	"github.com/1buran/ghost-messenger/types"
)

// ErrSenderMismatch is returned when a control message names a sender that does
// not match the stored message: an ACK from another peer, or a DELETE or EDIT
// from someone other than the author.
var ErrSenderMismatch = errors.New("sender does not match the message peer")

const (
	// sendAttempts is how many delivery attempts a message gets before it waits
	// for the peer to appear online again.
	sendAttempts = 3
	// retryDelay separates the attempts so a failed dial is not hammered.
	retryDelay = 500 * time.Millisecond
)

// QueuedMessage is one outgoing message that the sender may pick up.
type QueuedMessage struct {
	ID   []byte
	Peer types.GhostID
}

// SavedMessage is one outgoing message that was stored and may be woken.
type SavedMessage struct {
	Peer types.GhostID
	ID   string
}

// queueStore reads the outgoing queue and applies its timeouts.
type queueStore interface {
	LoadQueuedMessageIDs(peer types.GhostID) ([][]byte, error)
	SweepMessageQueue(now time.Time, ttl, sendingTimeout, ackTimeout time.Duration) (SweepResult, error)
}

// deliverer sends one stored message by ID. A retryable failure is returned so
// the worker can stop draining the peer until it appears online again.
type deliverer interface {
	Deliver(id []byte) error
}

// failedNotifier marks an outgoing message as failed in the UI.
type failedNotifier interface {
	NotifyFailed(messageID string)
}

// Worker maintains the outgoing queue: it drains it on new messages and presence
// changes, expires messages past QueueTTL, and requeues stuck sends. The
// database is the source of truth; the signals only tell it when to look.
type Worker struct {
	store     queueStore
	deliverer deliverer
	notify    failedNotifier
}

// NewWorker returns a Worker. All dependencies must be non-nil.
func NewWorker(store queueStore, d deliverer, notify failedNotifier) (*Worker, error) {
	switch {
	case store == nil:
		return nil, errors.New("queue store is nil")
	case d == nil:
		return nil, errors.New("deliverer is nil")
	case notify == nil:
		return nil, errors.New("failed notifier is nil")
	}
	return &Worker{store: store, deliverer: d, notify: notify}, nil
}

// Update implements core.Model.
func (w *Worker) Update(msg core.Msg) core.Effect {
	switch msg := msg.(type) {
	case MessageQueued:
		return w.deliver([]string{msg.ID})
	case MessagesQueued:
		return w.deliverSaved(msg.Messages)
	case presence.Changes:
		return w.drain(msg)
	case core.Timer:
		if msg.Label != SweepInterval {
			return nil
		}
		return w.sweep(SendingTimeout)
	case RecoverQueue:
		return w.sweep(0)
	}
	return nil
}

// sweep applies the queue timeouts, reports expired messages and wakes the
// queues that are ready to be drained.
func (w *Worker) sweep(sendingTimeout time.Duration) core.Effect {
	return func() core.Msg {
		result, err := w.store.SweepMessageQueue(time.Now(), QueueTTL, sendingTimeout, AckTimeout)
		if err != nil {
			logger.Warn("failed to sweep the outgoing queue", "error", err)
		}
		for _, id := range result.Expired {
			logger.Fail("outgoing message expired", "id", id, "ttl", QueueTTL)
			w.notify.NotifyFailed(id)
		}
		for _, queue := range result.Ready {
			w.deliverQueue(queue.Peer, queue.IDs)
		}
		return nil
	}
}

// deliver sends the stored messages by ID. It stops on the first retryable
// failure: the peer is unreachable, so the rest of its queue waits for the next
// presence signal.
func (w *Worker) deliver(ids []string) core.Effect {
	if len(ids) == 0 {
		return nil
	}
	return func() core.Msg {
		for _, id := range ids {
			if err := w.deliverWithRetries([]byte(id)); err != nil {
				logger.Debug("message delivery stopped", "id", id, "error", err)
				return nil
			}
		}
		return nil
	}
}

// deliverSaved sends a batch of stored messages, grouped by peer so a failure
// stops only that peer's group.
func (w *Worker) deliverSaved(messages []SavedMessage) core.Effect {
	if len(messages) == 0 {
		return nil
	}

	peers := make([]types.GhostID, 0, len(messages))
	groups := make(map[types.GhostID][][]byte, len(messages))
	seen := make(map[types.GhostID]struct{}, len(messages))
	for _, message := range messages {
		if _, ok := seen[message.Peer]; !ok {
			seen[message.Peer] = struct{}{}
			peers = append(peers, message.Peer)
		}
		groups[message.Peer] = append(groups[message.Peer], []byte(message.ID))
	}

	return func() core.Msg {
		for _, peer := range peers {
			w.deliverQueue(peer, groups[peer])
		}
		return nil
	}
}

// drain retries the queue of every peer that came online in this scan.
func (w *Worker) drain(changes presence.Changes) core.Effect {
	peers := make([]types.GhostID, 0, len(changes))
	for _, change := range changes {
		if change.Online {
			peers = append(peers, change.Peer)
		}
	}
	return w.drainPeers(peers)
}

// drainPeers retries the queue of every given peer.
func (w *Worker) drainPeers(peers []types.GhostID) core.Effect {
	if len(peers) == 0 {
		return nil
	}
	return func() core.Msg {
		w.drainNow(peers)
		return nil
	}
}

// drainNow sends the queued messages of the peers. A retryable failure stops
// only that peer's queue; the other peers are still tried.
func (w *Worker) drainNow(peers []types.GhostID) {
	for _, peer := range peers {
		ids, err := w.store.LoadQueuedMessageIDs(peer)
		if err != nil {
			logger.Warn("failed to load the outgoing queue", "peer", peer, "error", err)
			continue
		}
		w.deliverQueue(peer, ids)
	}
}

// deliverQueue sends one peer's IDs in order and stops that peer's queue on the
// first retryable failure.
func (w *Worker) deliverQueue(peer types.GhostID, ids [][]byte) {
	for _, id := range ids {
		if err := w.deliverWithRetries(id); err != nil {
			logger.Debug("message delivery stopped", "peer", peer, "id", string(id), "error", err)
			break
		}
	}
}

// deliverWithRetries makes up to sendAttempts attempts to deliver one message.
// It returns the last retryable error; a successful write, a permanent failure
// and a message claimed by another sender all return nil.
func (w *Worker) deliverWithRetries(id []byte) error {
	var err error
	for attempt := range sendAttempts {
		err = w.deliverer.Deliver(id)
		if err == nil {
			return nil
		}
		if attempt+1 < sendAttempts {
			time.Sleep(retryDelay)
		}
	}
	return err
}
