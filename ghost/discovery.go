package ghost

import (
	"context"
	"fmt"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
)

const ServiceTag = "ghost-messenger-p2p"

type discoveryNotifee struct {
	h host.Host
}

// HandlePeerFound executes every time when the new peer has found.
func (n *discoveryNotifee) HandlePeerFound(pi peer.AddrInfo) {
	fmt.Printf("GHOST: new peer found: %s\n", pi.ID.String())

	// Auto connect to new peer:
	if err := n.h.Connect(context.Background(), pi); err != nil {
		fmt.Printf("GHOST: peer connect failed %s: %s\n", pi.ID.ShortString(), err)
	}
}

// SetupDiscovery starts mDNS discovery
func SetupDiscovery(h host.Host) error {
	// _, err := net.InterfaceAddrs()
	// if err != nil {
	// 	return fmt.Errorf("net.InterfaceAddrs failure: %w", err)
	// }

	s := mdns.NewMdnsService(h, ServiceTag, &discoveryNotifee{h: h})
	return s.Start()
}
