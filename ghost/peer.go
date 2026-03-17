package ghost

import "github.com/libp2p/go-libp2p"

var peerID string

func initPeer() {
	if h, err := libp2p.New(libp2p.ListenAddrStrings("/ip4/0.0.0.0/tcp/0")); err != nil {
		peerID = "INIT Peer Failure: " + err.Error()
	} else {
		peerID = h.ID().String()
	}
}
