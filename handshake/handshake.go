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
	// retryInterval is how often the cold queue rescans stored requests.
	retryInterval = 15 * time.Second
	// queueSize bounds both the hot (click) and cold (pending scan) queues.
	queueSize = 64
)

// Roster is the contact state the handshake needs.
type Roster interface {
	Add(id types.GhostID, node types.PeerID, bot bool) error
	ID(id types.PeerID) types.GhostID
	Saved(id types.GhostID) bool
	SetAlias(id types.GhostID, alias string)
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
	myPeerID  types.GhostID
	alias     func() string
	outbox    chan outbound
	pending   chan outbound
}

type outbound struct {
	node types.PeerID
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
		pending:   make(chan outbound, queueSize),
	}, nil
}

// Run starts the hot and cold delivery workers and waits for ctx. The hot
// worker serves requests clicked by the user; the cold worker drains the
// periodic scan of stored requests. Both stop when ctx is done.
func (h *handshake) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { h.deliverOutbox(ctx) })
	wg.Go(func() { h.scanPending(ctx) })
	wg.Go(func() { h.deliverPending(ctx) })

	<-ctx.Done()
	wg.Wait()
}

// deliverOutbox handles a request as soon as the user clicks MEET. A failure is
// only logged: the request is already stored, and the pending scan retries it.
func (h *handshake) deliverOutbox(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case out := <-h.outbox:
			if err := h.deliver(ctx, out.node); err != nil {
				if ctx.Err() != nil {
					return
				}
				logger.Warn("failed to deliver meet request", "peer", out.node, "error", err)
			}
		}
	}
}

// scanPending periodically feeds the cold queue with stored requests that the
// peer has not acknowledged yet.
func (h *handshake) scanPending(ctx context.Context) {
	ticker := time.NewTicker(retryInterval)
	defer ticker.Stop()

	for {
		h.enqueuePending(ctx)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// enqueuePending scans the outgoing requests and sends the undelivered ones to
// the cold queue. A full queue is safe: the next scan tries again.
func (h *handshake) enqueuePending(ctx context.Context) {
	err := h.repo.EachOutMeet(func(_ types.GhostID, node types.PeerID, delivered bool) bool {
		if delivered {
			return true
		}

		select {
		case <-ctx.Done():
			return false
		case h.pending <- outbound{node: node}:
			return true
		default:
			logger.Warn("pending meet queue is full, retrying on the next scan")
			return false
		}
	})
	if err != nil {
		logger.Warn("failed to scan pending meet requests", "error", err)
	}
}

// deliverPending delivers requests from the cold queue. A failure is only
// logged: the request stays stored and the next scan retries it.
func (h *handshake) deliverPending(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case out := <-h.pending:
			if err := h.deliver(ctx, out.node); err != nil {
				if ctx.Err() != nil {
					return
				}
				logger.Warn("failed to deliver pending meet request", "peer", out.node, "error", err)
			}
		}
	}
}

func (h *handshake) deliver(ctx context.Context, node types.PeerID) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	if err := h.connector.Connect(ctx, node); err != nil {
		return fmt.Errorf("failed to connect to the meet peer: %w", err)
	}
	if err := h.chat.SendMeetRequest(h.alias(), node); err != nil {
		return fmt.Errorf("failed to send the meet request: %w", err)
	}
	return nil
}

// SetDeviceList installs the optional device-list sender. A secondary has no
// account key and therefore no sender.
func (h *handshake) SetDeviceList(devices DeviceList) {
	h.devices = devices
}

func (h *handshake) saveContact(id types.GhostID, node types.PeerID, alias string) error {
	if err := h.roster.Add(id, node, false); err != nil {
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

func (h *handshake) sendAccept(node types.PeerID) error {
	return h.chat.SendMeetAccept(h.alias(), node)
}

func (h *handshake) sendDecline(node types.PeerID) error {
	return h.chat.SendMeetDecline(h.alias(), node)
}

func (h *handshake) sendMeetAck(node types.PeerID) {
	if err := h.chat.SendMeetAck(node); err != nil {
		logger.Warn("failed to acknowledge the meet request", "peer", node, "error", err)
	}
}
