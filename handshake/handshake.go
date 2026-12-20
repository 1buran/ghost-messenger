// Package handshake owns the MEET handshake: local actions, peer events and the
// pending request state.
package handshake

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/types"
)

// logger reports meet-state failures that have no caller to return them to.
var logger = logging.New("handshake")

// ErrNoMeetRequest reports that there is no incoming meet request for the
// contact; it has already been accepted, declined, expired or never existed.
var ErrNoMeetRequest = errors.New("no pending meet request")

const (
	// sendTimeout bounds one delivery attempt: DHT lookup, connect and send.
	sendTimeout = 20 * time.Second
	// scanInterval is how often stored pending entries are checked for due retries.
	scanInterval = 15 * time.Second
	// retryBase and retryMax bound the per-peer retry backoff after a failed
	// delivery: 30s, 1m, 2m, 4m, 8m, then capped at 15m.
	retryBase = 30 * time.Second
	retryMax  = 15 * time.Minute
	// queueSize bounds the hot (click) delivery queue.
	queueSize = 64
)

// Roster is the contact state the handshake needs.
type Roster interface {
	Add(id types.GhostID, node types.PeerID, bot bool) error
	ID(id types.PeerID) types.GhostID
	Saved(id types.GhostID) bool
	SetAlias(id types.GhostID, alias string)
	SetBot(id types.GhostID)
}

// MeetChat sends explicit MEET protocol messages during the handshake.
type MeetChat interface {
	SendMeetRequest(alias string, to types.PeerID) error
	SendMeetAccept(alias string, to types.PeerID) error
	SendMeetDecline(alias string, to types.PeerID) error
	SendMeetAck(to types.PeerID) error
}

// Connector resolves a peer ID through the DHT and connects to it. MEET to a
// peer outside contacts is sent only on explicit user action, so this is the on-demand dial
// path; no peer outside contacts is stored as a contact.
type Connector interface {
	Connect(ctx context.Context, node types.PeerID) error
}

// ProtocolDiscovery reports whether a peer serves the typed bot protocol.
type ProtocolDiscovery interface {
	SupportsBot(node types.PeerID) bool
}

// DeviceList queues the signed account device list for a saved contact.
type DeviceList interface {
	Send(to types.GhostID) error
}

// MeetRepository stores pending meet requests. The storage layer owns the key
// layout and the atomic transitions; the handshake only decides what a request
// means. The entries expire, so a stale request cannot accept a MEET forever.
type MeetRepository interface {
	SaveInMeet(id types.GhostID, node types.PeerID, alias string) error
	PopInMeet(id types.GhostID) (types.PeerID, string, bool, error)
	NextInMeet() (types.GhostID, types.PeerID, string, bool, error)
	EachInMeet(fn func(id types.GhostID, alias string) bool) error
	DeleteInMeet(id types.GhostID) error
	SaveOutMeet(id types.GhostID, node types.PeerID) error
	EachOutMeet(fn func(id types.GhostID, node types.PeerID, delivered bool) bool) error
	MarkOutMeetDelivered(id types.GhostID) (bool, error)
	PopOutMeet(id types.GhostID) (bool, error)
	IsRequestedMeet(id types.GhostID) (bool, error)
	DeleteInOutMeet(id types.GhostID) error
	SaveAcceptMeet(id types.GhostID, node types.PeerID) error
	EachAcceptMeet(fn func(id types.GhostID, node types.PeerID) bool) error
	DeleteAcceptMeet(id types.GhostID) error
}

// handshake owns the MEET handshake. It holds the dependencies shared by the
// local actions and the peer events; the methods are grouped by theme in
// actions.go and events.go.
type handshake struct {
	roster    Roster
	chat      MeetChat
	repo      MeetRepository
	connector Connector
	devices   DeviceList
	protocols ProtocolDiscovery
	myPeerID  types.GhostID
	alias     func() string
	outbox    chan outbound
}

type outbound struct {
	id     types.GhostID
	node   types.PeerID
	accept bool
}

type retryState struct {
	attempts int
	next     time.Time
}

// New returns the MEET handshake service.
func New(
	roster Roster,
	chat MeetChat,
	repo MeetRepository,
	connector Connector,
	myPeerID types.GhostID,
	alias func() string,
) (*handshake, error) {
	switch {
	case roster == nil:
		return nil, errors.New("roster is nil")
	case chat == nil:
		return nil, errors.New("chat is nil")
	case repo == nil:
		return nil, errors.New("meet repository is nil")
	case connector == nil:
		return nil, errors.New("connector is nil")
	case alias == nil:
		return nil, errors.New("alias source is nil")
	}
	return &handshake{
		roster:    roster,
		chat:      chat,
		repo:      repo,
		connector: connector,
		myPeerID:  myPeerID,
		alias:     alias,
		outbox:    make(chan outbound, queueSize),
	}, nil
}

// Run starts the hot and pending delivery workers and waits for ctx. The hot
// worker serves requests clicked by the user; the pending worker retries
// stored requests and accepts with a per-peer backoff. Both stop when ctx is
// done.
func (h *handshake) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { h.deliverOutbox(ctx) })
	wg.Go(func() { h.retryPending(ctx) })

	<-ctx.Done()
	wg.Wait()
}

// deliverOutbox handles a request or an accept as soon as the user clicks. A
// failure is only logged: the entry is already stored, and the pending retry
// loop delivers it in the background.
func (h *handshake) deliverOutbox(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case out := <-h.outbox:
			if err := h.deliverOut(ctx, out); err != nil {
				if ctx.Err() != nil {
					return
				}
				if out.accept {
					logger.Warn("failed to deliver meet accept", "peer", out.node, "error", err)
					continue
				}
				logger.Warn("failed to deliver meet request", "peer", out.node, "error", err)
			}
		}
	}
}

// retryDelay returns the pause before the next delivery attempt: 30s, 1m,
// 2m, 4m, 8m, then capped at retryMax.
func retryDelay(attempts int) time.Duration {
	return min(retryBase<<min(attempts-1, 5), retryMax)
}

// retryPending retries stored requests that the peer has not acknowledged yet
// and accepts that were not delivered while the requester was offline. A peer
// whose attempt failed is skipped until its backoff expires, so an offline
// peer is not looked up by DHT on every scan.
func (h *handshake) retryPending(ctx context.Context) {
	retries := make(map[types.PeerID]retryState)
	ticker := time.NewTicker(scanInterval)
	defer ticker.Stop()

	for {
		h.retryDue(ctx, retries)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// retryDue collects stored items whose backoff expired, then delivers them
// outside the repository read transaction.
func (h *handshake) retryDue(ctx context.Context, retries map[types.PeerID]retryState) {
	now := time.Now()
	due := make([]outbound, 0)

	err := h.repo.EachOutMeet(func(_ types.GhostID, node types.PeerID, delivered bool) bool {
		if delivered {
			return true
		}
		if state, ok := retries[node]; !ok || !now.Before(state.next) {
			due = append(due, outbound{node: node})
		}
		return true
	})
	if err != nil {
		logger.Warn("failed to scan pending meet requests", "error", err)
	}

	err = h.repo.EachAcceptMeet(func(id types.GhostID, node types.PeerID) bool {
		if state, ok := retries[node]; !ok || !now.Before(state.next) {
			due = append(due, outbound{id: id, node: node, accept: true})
		}
		return true
	})
	if err != nil {
		logger.Warn("failed to scan pending meet accepts", "error", err)
	}

	for _, out := range due {
		if ctx.Err() != nil {
			return
		}
		// Another due item for the same peer may have failed in this pass.
		if state, ok := retries[out.node]; ok && time.Now().Before(state.next) {
			continue
		}
		h.retryOne(ctx, retries, out)
	}
}

// retryOne makes one delivery attempt and records the backoff on failure.
func (h *handshake) retryOne(ctx context.Context, retries map[types.PeerID]retryState, out outbound) {
	err := h.deliverOut(ctx, out)
	if err == nil {
		delete(retries, out.node)
		return
	}
	if ctx.Err() != nil {
		return
	}

	state := retries[out.node]
	state.attempts++
	state.next = time.Now().Add(retryDelay(state.attempts))
	retries[out.node] = state

	if out.accept {
		logger.Warn("failed to deliver pending meet accept", "peer", out.node, "error", err)
		return
	}
	logger.Warn("failed to deliver pending meet request", "peer", out.node, "error", err)
}

func (h *handshake) deliverOut(ctx context.Context, out outbound) error {
	if out.accept {
		return h.deliverAccept(ctx, out.id, out.node)
	}
	return h.deliver(ctx, out.node)
}

func (h *handshake) deliver(ctx context.Context, node types.PeerID) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	if err := h.connector.Connect(ctx, node); err != nil {
		return fmt.Errorf("failed to connect to the meet peer: %w", err)
	}
	// Identify fills the supported protocols on connect: a contact imported
	// before the peer was seen is marked as a bot as soon as it answers.
	if id := h.roster.ID(node); id != "" && h.isBot(node) {
		h.roster.SetBot(id)
	}
	if err := h.chat.SendMeetRequest(h.alias(), node); err != nil {
		return fmt.Errorf("failed to send the meet request: %w", err)
	}
	return nil
}

// deliverAccept writes a stored MEET_ACCEPT and drops it once the stream is
// written. A failed write stays stored for the background scan.
func (h *handshake) deliverAccept(ctx context.Context, id types.GhostID, node types.PeerID) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	if err := h.connector.Connect(ctx, node); err != nil {
		return fmt.Errorf("failed to connect to the meet peer: %w", err)
	}
	if err := h.chat.SendMeetAccept(h.alias(), node); err != nil {
		return fmt.Errorf("failed to send the meet accept: %w", err)
	}
	if err := h.repo.DeleteAcceptMeet(id); err != nil {
		return fmt.Errorf("failed to clear the meet accept: %w", err)
	}
	return nil
}

// SetDeviceList installs the optional device-list sender. A secondary has no
// account key and therefore no sender.
func (h *handshake) SetDeviceList(devices DeviceList) {
	h.devices = devices
}

// SetProtocolDiscovery installs the protocol check used when a peer joins the
// roster. The check reads the local peerstore only; a peer that is offline at
// add time is picked up later by the background presence scan.
func (h *handshake) SetProtocolDiscovery(protocols ProtocolDiscovery) {
	h.protocols = protocols
}

func (h *handshake) isBot(node types.PeerID) bool {
	return h.protocols != nil && h.protocols.SupportsBot(node)
}

func (h *handshake) saveContact(id types.GhostID, node types.PeerID, alias string) error {
	if err := h.roster.Add(id, node, h.isBot(node)); err != nil {
		return fmt.Errorf("failed to save the met contact: %w", err)
	}
	h.roster.SetAlias(id, alias)
	if h.devices != nil {
		if err := h.devices.Send(id); err != nil {
			logger.Warn("failed to queue the account device list for the new contact",
				"peer", id, "error", err)
		}
	}
	return nil
}

func (h *handshake) sendDecline(node types.PeerID) error {
	return h.chat.SendMeetDecline(h.alias(), node)
}

func (h *handshake) sendMeetAck(node types.PeerID) {
	if err := h.chat.SendMeetAck(node); err != nil {
		logger.Warn("failed to acknowledge the meet request", "peer", node, "error", err)
	}
}
