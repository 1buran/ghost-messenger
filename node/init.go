package node

import (
	"context"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	rcmgr "github.com/libp2p/go-libp2p/p2p/host/resource-manager"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"

	"github.com/1buran/ghost-messenger/logging"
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

	// resource limits: libp2p bounds the streams and the transport memory a peer
	// and the node as a whole may spend. Without a resource manager there is no
	// bound at all, and every stream that is read costs a goroutine and a buffer
	// while a peer keeps it open. The limits are scaled from 1 GiB instead of
	// the device memory (rcmgr limits.AutoScale): the node also runs on a phone,
	// where the app gets far less than the total RAM.
	limits := rcmgr.DefaultLimits
	libp2p.SetDefaultServiceLimits(&limits)
	rm, err := rcmgr.NewResourceManager(rcmgr.NewFixedLimiter(limits.Scale(1<<30, 1024)))
	if err != nil {
		return nil, fmt.Errorf("rcmgr init failed: %w", err)
	}

	// The wildcard listeners bind every interface, but on Android libp2p
	// resolves them through net.InterfaceAddrs, which is restricted for apps
	// and yields loopback only. Explicit addresses found by the UDP-dial probe
	// are reported as is, so the node advertises a LAN address as well.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	listenAddrs := deviceListenAddrs(ctx)
	cancel()
	listenAddrs = append([]string{
		"/ip4/0.0.0.0/tcp/0",
		"/ip4/0.0.0.0/udp/0/quic-v1",
		"/ip6/::/tcp/0",
		"/ip6/::/udp/0/quic-v1",
	}, listenAddrs...)

	// base options: listen addresses, connection manager settings
	ops := []libp2p.Option{
		libp2p.ListenAddrStrings(listenAddrs...),
		libp2p.ConnectionManager(cm),
		libp2p.Identity(priv),
		libp2p.ResourceManager(rm),

		// NATPortMap asks the local router for UPnP/NAT-PMP port mappings.
		// Discovery is best-effort: unsupported routers simply leave the
		// advertised addresses private.
		libp2p.NATPortMap(),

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

	if resolver := newMultiaddrResolver(); resolver != nil {
		ops = append(ops, libp2p.MultiaddrResolver(resolver))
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
