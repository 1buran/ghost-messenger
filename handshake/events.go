// This file owns peer meet events: an explicit MEET_REQUEST, accept, decline or
// alias update that arrived from the network.

package handshake

import (
	"errors"
	"fmt"

	"github.com/1buran/ghost-messenger/types"
)

// RequestResult tells the router what happened to a MEET_REQUEST.
type RequestResult int

const (
	// RequestStored means the request is stored and waits for the user.
	RequestStored RequestResult = iota
	// RequestMutuallyAccepted means both sides asked at once: the contact is
	// saved.
	RequestMutuallyAccepted
	// RequestFromKnownContact means the sender is already a contact: its name is
	// updated.
	RequestFromKnownContact
)

// PeerRequested processes an explicit MEET_REQUEST. A saved contact is accepted
// at once; a mutual request is accepted as well. Only a request from a peer
// outside contacts with no local request is stored for the user to answer.
func (h *handshake) PeerRequested(from types.GhostID, node types.PeerID, alias string) (RequestResult, error) {
	if node == "" {
		return RequestStored, errors.New("meet sender is unknown")
	}

	if h.roster.Saved(from) {
		if err := h.repo.DeleteInOutMeet(from); err != nil {
			return RequestFromKnownContact, fmt.Errorf("failed to clear the meet state: %w", err)
		}
		h.roster.SetAlias(from, alias)
		h.sendMeetAck(node)
		if err := h.sendAccept(node); err != nil {
			return RequestFromKnownContact, fmt.Errorf("failed to send the meet accept: %w", err)
		}
		return RequestFromKnownContact, nil
	}

	accepted, err := h.repo.PopOutMeet(from)
	if err != nil {
		return RequestStored, fmt.Errorf("failed to consume the outgoing meet request: %w", err)
	}
	if accepted {
		if err := h.saveContact(from, node, alias); err != nil {
			return RequestMutuallyAccepted, err
		}
		h.sendMeetAck(node)
		if err := h.sendAccept(node); err != nil {
			return RequestMutuallyAccepted, fmt.Errorf("failed to send the meet accept: %w", err)
		}
		return RequestMutuallyAccepted, nil
	}

	if err := h.repo.SaveInMeet(from, node, alias); err != nil {
		return RequestStored, fmt.Errorf("failed to store the incoming meet request: %w", err)
	}
	h.sendMeetAck(node)
	return RequestStored, nil
}

// PeerAccepted saves the peer whose MEET_REQUEST was answered. It returns false
// when no local request exists: an unsolicited accept is ignored.
func (h *handshake) PeerAccepted(from types.GhostID, node types.PeerID, alias string) (bool, error) {
	accepted, err := h.repo.PopOutMeet(from)
	if err != nil {
		return false, fmt.Errorf("failed to consume the outgoing meet request: %w", err)
	}
	if !accepted {
		return false, nil
	}

	if h.roster.Saved(from) {
		h.roster.SetAlias(from, alias)
		return true, nil
	}

	if err := h.saveContact(from, node, alias); err != nil {
		return false, err
	}
	return true, nil
}

// todo: after a decline, store a cooldown for the peer. Request must refuse a
// new MEET until it expires and report "User declined your meet, you can send a
// new meet after some time". The receiver should also ignore repeated requests
// while the cooldown lasts, so a modified client cannot bypass the wait, and a
// stranger cannot keep pestering the user.
//
// PeerDeclined drops the outgoing request and reports whether there was one to
// drop.
func (h *handshake) PeerDeclined(from types.GhostID) (bool, error) {
	declined, err := h.repo.PopOutMeet(from)
	if err != nil {
		return false, fmt.Errorf("failed to consume the outgoing meet request: %w", err)
	}
	return declined, nil
}

// PeerDelivered marks the outgoing request as delivered when the peer
// acknowledges MEET_REQUEST. The request stays in storage until accept, decline
// or the TTL; the marker only stops redelivery.
func (h *handshake) PeerDelivered(from types.GhostID) error {
	if _, err := h.repo.MarkOutMeetDelivered(from); err != nil {
		return fmt.Errorf("failed to mark the meet request delivered: %w", err)
	}
	return nil
}

// PeerUpdated applies a name change from a saved contact. A peer outside
// contacts cannot rename itself into the roster.
func (h *handshake) PeerUpdated(from types.GhostID, alias string) (bool, error) {
	if !h.roster.Saved(from) {
		return false, nil
	}
	h.roster.SetAlias(from, alias)
	return true, nil
}
