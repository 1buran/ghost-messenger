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

// HostOptions configures optional network behavior of the libp2p host.
type HostOptions struct {
	IPv6       bool
	NATPortMap bool
	PortStart  int
	PortCount  int
	Relays     map[string][]string
}

var defaultHostOptions = HostOptions{
	NATPortMap: true,
	PortStart:  4000,
	PortCount:  100,
}

// NewHost creates the libp2p host with the default network options: IPv6
// disabled, NATPortMap enabled, and the listen port chosen from 4000-4099.
func NewHost(priv crypto.PrivKey, enableDHT bool) (host.Host, error) {
	return NewHostWithOptions(priv, enableDHT, defaultHostOptions)
}

// NewHostWithOptions creates the libp2p host with the connection manager
// limits and, when enableDHT is set, relay and hole punching support. An
// invalid or zero port range selects ephemeral ports.
func NewHostWithOptions(priv crypto.PrivKey, enableDHT bool, opts HostOptions) (host.Host, error) {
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

	relays, err := RelayAddrInfos(opts.Relays)
	if err != nil {
		logger.Warn("invalid relay addresses, running without relay", "error", err)
		relays = nil
	}
	hasRelay := len(relays) > 0

	newHost := func(port int) (host.Host, error) {
		// The wildcard listeners bind every interface, but on Android libp2p
		// resolves them through net.InterfaceAddrs, which is restricted for apps
		// and yields loopback only. Explicit addresses found by the UDP-dial probe
		// are reported as is, so the node advertises a LAN address as well. IPv6
		// listeners exist only when the user enabled IPv6 in settings.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		listenAddrs := hostListenAddrs(ctx, opts.IPv6, port)
		cancel()

		// base options: listen addresses, connection manager settings
		ops := []libp2p.Option{
			libp2p.ListenAddrStrings(listenAddrs...),
			libp2p.ConnectionManager(cm),
			libp2p.Identity(priv),
			libp2p.ResourceManager(rm),
		}

		// NATPortMap asks the local router for UPnP/NAT-PMP port mappings.
		// Discovery is best-effort: unsupported routers simply leave the
		// advertised addresses private.
		if opts.NATPortMap {
			ops = append(ops, libp2p.NATPortMap())
		}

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

		if resolver := newMultiaddrResolver(); resolver != nil {
			ops = append(ops, libp2p.MultiaddrResolver(resolver))
		}

		// configure p2p node to able works through interner - use DHT, Hole Punching etc
		if enableDHT || hasRelay {
			ops = append(ops,
				libp2p.EnableRelay(),
				libp2p.EnableHolePunching(), // NAT (STUN)
			)
		}
		if hasRelay {
			ops = append(ops,
				// A configured relay is used even when AutoNAT has not detected
				// private reachability yet: start the reservation immediately.
				libp2p.ForceReachabilityPrivate(),
				libp2p.EnableAutoRelayWithStaticRelays(relays),
			)
		}

		return libp2p.New(ops...)
	}

	port := freeListenPort(opts.PortStart, opts.PortCount)
	h, err := newHost(port)
	if err != nil && port != 0 {
		logger.Warn("failed to listen on configured port, using ephemeral ports",
			"port", port, "error", err)
		h, err = newHost(0)
	}
	if err != nil {
		return nil, fmt.Errorf("node init failed: %w", err)
	}
	return h, nil
}
