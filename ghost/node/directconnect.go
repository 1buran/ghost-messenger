package node

import (
	"context"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"
)

// ConnectToPeer connects to given multiaddr.
// This is direct connect used for connection of androids that found each other
// with Android NSD Service.
func ConnectToPeer(h host.Host, addr string) string {
	if h == nil {
		return "Node not initialized"
	}

	// expected addr format: /ip4/192.168.1.5/tcp/4567/p2p/Qm...
	maddr, err := multiaddr.NewMultiaddr(addr)
	if err != nil {
		return "Invalid multiaddr: " + err.Error()
	}

	info, err := peer.AddrInfoFromP2pAddr(maddr)
	if err != nil {
		return "Invalid peer info: " + err.Error()
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := h.Connect(ctx, *info); err != nil {
			fmt.Printf("GHOST: connect to %s failed: %s\n", info.ID, err)
		} else {
			fmt.Printf("GHOST: connect to %s succeeded\n", info.ID)
		}
	}()

	return "Connecting..."
}
