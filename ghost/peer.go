package ghost

import (
	"fmt"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/multiformats/go-multiaddr"
)

var peerID string
var GlobalHost host.Host

func initPeer(setupDiscovery func(h host.Host) error) {
	if h, err := libp2p.New(libp2p.ListenAddrStrings("/ip4/0.0.0.0/tcp/0")); err != nil {
		peerID = "INIT Peer Failure: " + err.Error()
	} else {
		GlobalHost = h
		peerID = h.ID().String()
		if err := setupDiscovery(h); err != nil {
			fmt.Printf("GHOST: setupDiscovery failed: %s", err)
		}
	}
}

func GetPeerID() string { return peerID }

func GetP2PPort() int {
	if GlobalHost == nil {
		return 0
	}
	for _, addr := range GlobalHost.Addrs() {
		if p, err := addr.ValueForProtocol(multiaddr.P_TCP); err == nil {
			var port int
			fmt.Sscanf(p, "%d", &port)
			return port
		}
	}
	return 0
}
