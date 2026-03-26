package node

import (
	"fmt"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/multiformats/go-multiaddr"
)

func ExtractPort(h host.Host) (port int) {
	if h != nil {
		for _, addr := range h.Addrs() {
			if p, err := addr.ValueForProtocol(multiaddr.P_TCP); err == nil {
				fmt.Sscanf(p, "%d", &port)
				return
			}
		}
	}
	return
}
