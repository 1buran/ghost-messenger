// This file owns local meet actions: the user asks a peer to meet, accepts or
// declines an incoming request, and the UI reads the pending state.

package handshake

import (
	"context"
	"fmt"

	"github.com/1buran/ghost-messenger/types"
)

// Request asks the peer to meet. The outgoing request is stored immediately, so
// the answer is recognised and the state survives a restart; actual delivery is
// retried by Run in the background. A pending incoming request from the same
// peer is superseded: the two sides asked at once, and the next explicit accept
// finishes the handshake.
func (h *handshake) Request(node types.PeerID) error {
	if node == "" {
		return nil
	}

	id := h.roster.ID(node)
	if id == "" || id == h.myPeerID {
		return nil
	}

	if err := h.repo.DeleteInMeet(id); err != nil {
		return fmt.Errorf("failed to clear the incoming meet request: %w", err)
	}
	if err := h.repo.SaveOutMeet(id, node); err != nil {
		return fmt.Errorf("failed to store the meet request: %w", err)
	}

	// Wake the hot queue; if it is full, the periodic pending scan delivers the
	// request later. The request is already stored, so nothing is lost.
	select {
	case h.outbox <- outbound{node: node}:
	default:
		logger.Warn("meet queue is full, retrying on the next pending scan", "peer", node)
	}
	return nil
}

// AcceptIncoming saves the peer outside contacts whose request waits for the user and sends
// an explicit MEET_ACCEPT. The request is taken atomically, so a second accept
// cannot save the same peer again. The contact is stored before the answer.
func (h *handshake) AcceptIncoming(id types.GhostID) error {
	node, alias, ok, err := h.repo.PopInMeet(id)
	if err != nil {
		return fmt.Errorf("failed to take the incoming meet request: %w", err)
	}
	if !ok {
		return ErrNoMeetRequest
	}

	// The contact may have been imported while the request waited. Saving it
	// again would rewrite the alias chosen at import, so only the answer goes
	// out.
	if h.roster.Saved(id) {
		if err := h.repo.DeleteInOutMeet(id); err != nil {
			return fmt.Errorf("failed to clear the meet state: %w", err)
		}
		return h.accept(id, node)
	}

	if err := h.saveContact(id, node, alias); err != nil {
		return err
	}
	return h.accept(id, node)
}

// accept stores the MEET_ACCEPT and tries to write it at once. A failed write
// stays stored for the background scan: the requester may be offline when the
// user accepts, and the answer must not be lost with the failed stream.
func (h *handshake) accept(id types.GhostID, node types.PeerID) error {
	if err := h.repo.SaveAcceptMeet(id, node); err != nil {
		return fmt.Errorf("failed to store the meet accept: %w", err)
	}
	if err := h.deliverAccept(context.Background(), id, node); err != nil {
		logger.Warn("failed to deliver the meet accept", "peer", node, "error", err)
	}
	return nil
}

// DeclineIncoming drops the incoming request and tells the requester that the
// answer is no. A missing request is not an error: the action is idempotent.
func (h *handshake) DeclineIncoming(id types.GhostID) error {
	node, _, ok, err := h.repo.PopInMeet(id)
	if err != nil {
		return fmt.Errorf("failed to take the incoming meet request: %w", err)
	}
	if !ok {
		return nil
	}

	return h.sendDecline(node)
}

// IsRequested reports whether a meet request to the peer is waiting for an answer.
func (h *handshake) IsRequested(id types.GhostID) bool {
	ok, err := h.repo.IsRequestedMeet(id)
	if err != nil {
		logger.Warn("failed to read the meet request", "peer", id, "error", err)
		return false
	}
	return ok
}

// Pending reports whether an outgoing MEET request to node awaits an answer.
// While it is pending, the node may send the answer, its device list and
// messages before the contact appears in the roster.
func (h *handshake) Pending(node types.PeerID) bool {
	if node == "" {
		return false
	}

	pending := false
	err := h.repo.EachOutMeet(func(_ types.GhostID, out types.PeerID, _ bool) bool {
		if out == node {
			pending = true
			return false
		}
		return true
	})
	if err != nil {
		logger.Warn("failed to read the outgoing meet request", "peer", node, "error", err)
		return false
	}
	return pending
}

// EachIncoming iterates over pending incoming requests. A request stays in
// meet:in until the answer or TTL, so a closed or missed prompt remains
// reachable from the PENDING MEETS list.
func (h *handshake) EachIncoming(fn func(id types.GhostID, alias string) bool) error {
	if err := h.repo.EachInMeet(fn); err != nil {
		return fmt.Errorf("failed to read the pending meet requests: %w", err)
	}
	return nil
}

// NextIncoming returns the first pending incoming request, or false when there
// is none. The client renders it after a restart, before another MEET arrives.
func (h *handshake) NextIncoming() (id types.GhostID, alias string, ok bool) {
	var err error
	id, _, alias, ok, err = h.repo.NextInMeet()
	if err != nil {
		logger.Warn("failed to read the pending meet requests", "error", err)
		ok = false
	}
	return
}
