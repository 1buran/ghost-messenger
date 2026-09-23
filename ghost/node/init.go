package node

import (
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"

	"github.com/1buran/ghost-messenger/ghost/logging"
)

// logger is the package logger: node status and transport errors go to the
// console and to the UI log tab.
var logger = logging.New("node")

// NewHost creates the libp2p host with the connection manager limits and,
// when enableDHT is set, relay and hole punching support.
func NewHost(priv crypto.PrivKey, enableDHT bool) (host.Host, error) {
	// save batery, use max 20 connections
	cm, err := connmgr.NewConnManager(
		20, // Low water mark
		50, // High water mark
		connmgr.WithGracePeriod(time.Minute),
	)
	if err != nil {
		return nil, fmt.Errorf("connmgr init failed: %w", err)
	}

	// base options: listen addresses, connection manager settings
	ops := []libp2p.Option{
		libp2p.ListenAddrStrings(
			"/ip4/0.0.0.0/tcp/0",
			"/ip4/0.0.0.0/udp/0/quic-v1",
			"/ip6/::/tcp/0",
			"/ip6/::/udp/0/quic-v1",
		),
		libp2p.ConnectionManager(cm),
		libp2p.Identity(priv),

		// note: cannot used due to android crash:
		// libp2p.AddrsFactory(func(addrs []multiaddr.Multiaddr) (filtered []multiaddr.Multiaddr) {
		// 	for _, addr := range addrs {
		// 		s := addr.String()
		// 		if strings.Contains(s, "/127.") ||
		// 			strings.Contains(s, "/::1/") ||
		// 			strings.Contains(s, "/ip6/fe80:") {
		// 			continue
		// 		}
		// 		filtered = append(filtered, addr)
		// 	}
		// 	return
		// }),
	}

	// configure p2p node to able works through interner - use DHT, Hole Punching etc
	if enableDHT {
		ops = append(ops,
			libp2p.EnableRelay(),
			libp2p.EnableHolePunching(), // NAT (STUN)
			// libp2p.ForceReachabilityPrivate(),
		)
	}

	h, err := libp2p.New(ops...)
	if err != nil {
		return nil, fmt.Errorf("node init failed: %w", err)
	}
	return h, nil
}
