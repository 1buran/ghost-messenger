package pairing

import (
	"errors"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestMasterTransitions(t *testing.T) {
	cases := []struct {
		name string
		from master
		typ  protocol.GhostPairing_Type
		next state
		ok   bool
	}{
		{"hello ack", waitHelloAck, protocol.GhostPairing_PAIR_ACK, waitComplete, true},
		{"accept while waiting ack", waitHelloAck, protocol.GhostPairing_PAIR_ACCEPT, nil, false},
		{"complete while waiting ack", waitHelloAck, protocol.GhostPairing_PAIR_COMPLETE, nil, false},
		{"complete", waitComplete, protocol.GhostPairing_PAIR_COMPLETE, masterDone, true},
		{"ack while waiting complete", waitComplete, protocol.GhostPairing_PAIR_ACK, nil, false},
		{"duplicate complete", masterDone, protocol.GhostPairing_PAIR_COMPLETE, masterDone, true},
		{"ack after done", masterDone, protocol.GhostPairing_PAIR_ACK, nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next, err := tc.from.allowTransition(tc.typ)
			if (err == nil) != tc.ok {
				t.Fatalf("allowTransition(%d, %s) = %v, want ok=%v", tc.from, tc.typ, err, tc.ok)
			}
			if tc.ok && next != tc.next {
				t.Fatalf("next state = %v, want %v", next, tc.next)
			}
		})
	}
}

func TestDeviceTransitions(t *testing.T) {
	cases := []struct {
		name string
		from device
		typ  protocol.GhostPairing_Type
		next state
		ok   bool
	}{
		{"hello", waitHello, protocol.GhostPairing_PAIR_HELLO, waitAccept, true},
		{"ack before hello", waitHello, protocol.GhostPairing_PAIR_ACK, nil, false},
		{"accept", waitAccept, protocol.GhostPairing_PAIR_ACCEPT, waitCompleteAck, true},
		{"hello after ack", waitAccept, protocol.GhostPairing_PAIR_HELLO, nil, false},
		{"complete ack", waitCompleteAck, protocol.GhostPairing_PAIR_ACK, deviceDone, true},
		{"accept while waiting ack", waitCompleteAck, protocol.GhostPairing_PAIR_ACCEPT, nil, false},
		{"duplicate complete ack", deviceDone, protocol.GhostPairing_PAIR_ACK, deviceDone, true},
		{"accept after done", deviceDone, protocol.GhostPairing_PAIR_ACCEPT, nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next, err := tc.from.allowTransition(tc.typ)
			if (err == nil) != tc.ok {
				t.Fatalf("allowTransition(%d, %s) = %v, want ok=%v", tc.from, tc.typ, err, tc.ok)
			}
			if tc.ok && next != tc.next {
				t.Fatalf("next state = %v, want %v", next, tc.next)
			}
		})
	}
}

func TestAllowRejectsForeignPeer(t *testing.T) {
	h := &handler{}
	session := pairing{
		peer:  types.PeerID("peer-a"),
		state: waitHelloAck,
	}

	_, err := h.allow(session, types.PeerID("peer-b"), protocol.GhostPairing_PAIR_ACK)
	if !errors.Is(err, ErrBadPairingResponse) {
		t.Fatalf("allow() error = %v, want %v", err, ErrBadPairingResponse)
	}
}

func TestAllowErrorRequiresKnownPeer(t *testing.T) {
	h := &handler{}

	session := pairing{state: waitHello}
	_, err := h.allow(session, types.PeerID("peer-a"), protocol.GhostPairing_PAIR_ERROR)
	if !errors.Is(err, ErrBadPairingResponse) {
		t.Fatalf("unbound error = %v, want %v", err, ErrBadPairingResponse)
	}

	session.peer = types.PeerID("peer-a")
	if _, err := h.allow(session, types.PeerID("peer-a"), protocol.GhostPairing_PAIR_ERROR); err != nil {
		t.Fatalf("bound error = %v", err)
	}
}
