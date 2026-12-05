package pairing

import "github.com/1buran/ghost-messenger/protocol"

// state validates an incoming frame and returns the next state.
type state interface {
	allowTransition(typ protocol.GhostPairDevices_Type) (state, error)
}

type master int

const (
	waitHelloAck master = iota // HELLO is sent, ACK is expected
	waitComplete               // ACCEPT is sent, COMPLETE is expected
	masterDone                 // ACK is sent; keep for duplicate COMPLETE
)

func (m master) allowTransition(typ protocol.GhostPairDevices_Type) (state, error) {
	switch m {
	case waitHelloAck:
		if typ == protocol.GhostPairDevices_PAIR_ACK {
			return waitComplete, nil
		}
	case waitComplete:
		if typ == protocol.GhostPairDevices_PAIR_COMPLETE {
			return masterDone, nil
		}
	case masterDone:
		if typ == protocol.GhostPairDevices_PAIR_COMPLETE {
			return masterDone, nil
		}
	}
	return nil, ErrBadPairingResponse
}

type device int

const (
	waitHello       device = iota // join token is active, HELLO is expected
	waitAccept                    // ACK is sent, ACCEPT is expected
	waitCompleteAck               // COMPLETE is sent, ACK is expected
	deviceDone                    // ACK is received; keep until TTL
)

func (d device) allowTransition(typ protocol.GhostPairDevices_Type) (state, error) {
	switch d {
	case waitHello:
		if typ == protocol.GhostPairDevices_PAIR_HELLO {
			return waitAccept, nil
		}
	case waitAccept:
		if typ == protocol.GhostPairDevices_PAIR_ACCEPT {
			return waitCompleteAck, nil
		}
	case waitCompleteAck:
		if typ == protocol.GhostPairDevices_PAIR_ACK {
			return deviceDone, nil
		}
	case deviceDone:
		if typ == protocol.GhostPairDevices_PAIR_ACK {
			return deviceDone, nil
		}
	}
	return nil, ErrBadPairingResponse
}
