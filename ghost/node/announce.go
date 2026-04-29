package node

import (
	"context"
	"fmt"

	"github.com/1buran/ghost-messenger/ghost/sse"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
)

func Announce(ctx context.Context, h host.Host) (kademlia *dht.IpfsDHT, rt *routing.RoutingDiscovery) {
	var err error
	kademlia, err = dht.New(ctx, h, dht.Mode(dht.ModeClient))
	if err != nil {
		sse.NotifyAboutError("✕ Create DHT failed: " + err.Error())
		return
	}
	sse.NotifyAboutTech("✓ Create DHT instance")

	rt = routing.NewRoutingDiscovery(kademlia)

	sse.NotifyAboutTech("⡻ Connecting to bootstrap relays...") // todo: check if this mandatory
	if err = kademlia.Bootstrap(ctx); err != nil {
		sse.NotifyAboutError("✕ Bootstrap error: " + err.Error())
	}
	sse.NotifyAboutTech("✓ Connect to DHT bootstrap relays")

	// connect to public relays
	for _, addr := range dht.DefaultBootstrapPeers {
		pi, err := peer.AddrInfoFromP2pAddr(addr)
		if err != nil {
			sse.NotifyAboutError("✕ peer.AddrInfoFromP2pAddr error: " + err.Error())
		}
		go func() {
			if err := h.Connect(ctx, *pi); err != nil {
				sse.NotifyAboutError("✕ Connect to public DHT relay failed: " + err.Error())
			} else {
				sse.NotifyAboutTech(
					fmt.Sprintf("✓ Connect to public DHT relay: %q", pi.ID))
			}
		}()
	}

	// util.Advertise(ctx, rt, GlobalRoom)
	return
}
