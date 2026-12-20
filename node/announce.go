package node

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
	"github.com/multiformats/go-multiaddr"
)

type state int32

const (
	disconnected state = iota
	dialing
	bootstapped
	connected
)

// ipniBootstrapAddrs mirror the libp2p bootstrap peers under the IPNI DNS
// name. The peer IDs are the same, but the addresses and ports differ, so a
// block of bootstrap.libp2p.io or its old IPs does not cut the node off from
// the DHT. The explicit IPv4 entries are a fallback for networks where DNSAddr
// resolution is blocked or broken; the DNS names stay first so a working
// resolver follows address changes.
var ipniBootstrapAddrs = []string{
	"/dnsaddr/bootstrap.ipni.io/p2p/QmNnooDu7bfjPFoTZYxMNLWUQJyrVwtbZg5gBMjTezGAJN",
	"/dnsaddr/bootstrap.ipni.io/p2p/QmQCU2EcMqAqQPR2i9bChDtGNJchTbq5TbXJJ16u19uLTa",
	"/dnsaddr/bootstrap.ipni.io/p2p/QmbLHAnMoJPWSCR5Zhtx6BHJX9KiKNN6tpvbUcqanj75Nb",
	"/dnsaddr/bootstrap.ipni.io/p2p/QmcZf59bWwK5XFi76CZX8cbJ4BhTzzA3gU1ZjYZcYW3dwt",

	// Explicit IPv4 addresses as of 2026-12-13.
	"/ip4/84.32.48.211/tcp/4011/p2p/QmNnooDu7bfjPFoTZYxMNLWUQJyrVwtbZg5gBMjTezGAJN",
	"/ip4/84.32.48.211/udp/4011/quic-v1/p2p/QmNnooDu7bfjPFoTZYxMNLWUQJyrVwtbZg5gBMjTezGAJN",
	"/ip4/84.32.48.211/tcp/4001/p2p/QmQCU2EcMqAqQPR2i9bChDtGNJchTbq5TbXJJ16u19uLTa",
	"/ip4/84.32.48.211/udp/4001/quic-v1/p2p/QmQCU2EcMqAqQPR2i9bChDtGNJchTbq5TbXJJ16u19uLTa",
	"/ip4/46.166.169.131/tcp/4001/p2p/QmbLHAnMoJPWSCR5Zhtx6BHJX9KiKNN6tpvbUcqanj75Nb",
	"/ip4/46.166.169.131/udp/4001/quic-v1/p2p/QmbLHAnMoJPWSCR5Zhtx6BHJX9KiKNN6tpvbUcqanj75Nb",
	"/ip4/5.199.165.77/tcp/4001/p2p/QmcZf59bWwK5XFi76CZX8cbJ4BhTzzA3gU1ZjYZcYW3dwt",
	"/ip4/5.199.165.77/udp/4001/quic-v1/p2p/QmcZf59bWwK5XFi76CZX8cbJ4BhTzzA3gU1ZjYZcYW3dwt",

	// WSS with an explicit SNI host, so the certificate still verifies when
	// DNS is unavailable.
	"/ip4/84.32.48.211/tcp/4453/tls/sni/chic-1-b.bootstrap.ipni.io/ws/p2p/QmNnooDu7bfjPFoTZYxMNLWUQJyrVwtbZg5gBMjTezGAJN",
	"/ip4/84.32.48.211/tcp/4443/tls/sni/chic-1.bootstrap.ipni.io/ws/p2p/QmQCU2EcMqAqQPR2i9bChDtGNJchTbq5TbXJJ16u19uLTa",
	"/ip4/46.166.169.131/tcp/4443/tls/sni/lith-1.bootstrap.ipni.io/ws/p2p/QmbLHAnMoJPWSCR5Zhtx6BHJX9KiKNN6tpvbUcqanj75Nb",
	"/ip4/5.199.165.77/tcp/4443/tls/sni/sing-1.bootstrap.ipni.io/ws/p2p/QmcZf59bWwK5XFi76CZX8cbJ4BhTzzA3gU1ZjYZcYW3dwt",
}

// bootstrapAddrs returns the DHT entry points: the libp2p defaults followed by
// the IPNI mirrors.
func bootstrapAddrs() []string {
	addrs := make([]string, 0, len(dht.DefaultBootstrapPeers)+len(ipniBootstrapAddrs))
	for _, addr := range dht.DefaultBootstrapPeers {
		addrs = append(addrs, addr.String())
	}
	return append(addrs, ipniBootstrapAddrs...)
}

type dhtConn struct {
	kademlia        *dht.IpfsDHT
	dial, bootstrap chan struct{}
	status          atomic.Int32
}

// NewDHTConnector returns a connector that keeps the DHT in touch with the
// bootstrap relays.
func NewDHTConnector(kademlia *dht.IpfsDHT) *dhtConn {
	return &dhtConn{
		kademlia:  kademlia,
		dial:      make(chan struct{}),
		bootstrap: make(chan struct{}),
	}
}

func (con *dhtConn) FireReady() {
	logger.WithPrefix("⢿").Info("[READY] NETWORK_ESTABLISHED")
}
func (con *dhtConn) FireDial() { con.dial <- struct{}{} }

// FireBootstrap signals the bootstrap loop. Several bootstrap peers may
// connect concurrently, so the signal must not block the dial goroutines.
func (con *dhtConn) FireBootstrap() {
	select {
	case con.bootstrap <- struct{}{}:
	default:
	}
}

func (con *dhtConn) CheckConnectivity(ctx context.Context, interval time.Duration) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			status := state(con.status.Load())
			if con.kademlia.RoutingTable().Size() > 0 {
				if status < connected {
					con.status.Store(int32(connected))
					con.FireReady()
				}
			} else {
				if status < dialing {
					con.status.Store(int32(dialing))
					con.FireDial()
				} else if status > dialing {
					// reset state cos the connections are dead or bootstrap failed
					con.status.Store(int32(disconnected))
				}
			}
			time.Sleep(interval)
		}
	}()
}

func (con *dhtConn) WaitDial(ctx context.Context) {
	go func() {
		for {
			select {
			case <-con.dial:
				logger.WithPrefix("⡻").Info("Routing is empty, connect to bootstrap relays required")
			case <-ctx.Done():
				return
			}

			var wg sync.WaitGroup
			for _, addr := range bootstrapAddrs() {
				pi, err := peer.AddrInfoFromString(addr)
				if err != nil {
					logger.Fail("failed to parse bootstrap peer address", "addr", addr, "error", err)
					continue
				}

				// concurrent connecting:
				p := *pi
				wg.Go(func() {
					if err := con.kademlia.Host().Connect(ctx, p); err != nil {
						logger.Fail("failed to dial public DHT relay", "relay", p.ID, "addr", addr, "error", err)
					} else {
						logger.Success("Dial to public DHT", "relay", p.ID, "addr", addr)
						con.FireBootstrap()
					}
				})
			}
			wg.Wait()
		}
	}()
}

func (con *dhtConn) WaitBootstrap(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(10 * time.Second) // debouncer
		defer ticker.Stop()

		var run bool
		for {
			select {
			case <-ctx.Done():
				return
			case <-con.bootstrap:
				run = true
			case <-ticker.C:
				if run {
					if err := con.kademlia.Bootstrap(ctx); err != nil {
						logger.Fail("bootstrap failed", "error", err)
					} else {
						logger.Success("Bootstrap DHT public relays")
					}
					con.status.Store(int32(bootstapped))
					run = false
				}
			}
		}
	}()
}

// filterAnnouncedAddrs drops loopback and unspecified addresses from the
// addresses the DHT publishes and caches, so a wildcard listener does not leak
// localhost into provider announcements.
func filterAnnouncedAddrs(addrs []multiaddr.Multiaddr) []multiaddr.Multiaddr {
	return multiaddr.FilterAddrs(addrs, isNotLoopback)
}

// Announce creates the DHT client for the host and keeps it connected to the
// bootstrap relays until ctx is done. On a DHT init failure it returns nil
// values and logs the error.
func Announce(ctx context.Context, h host.Host) (kademlia *dht.IpfsDHT, rt *routing.RoutingDiscovery) {
	var err error
	kademlia, err = dht.New(h, dht.Mode(dht.ModeClient), dht.AddressFilter(filterAnnouncedAddrs))
	if err != nil {
		logger.Fail("failed to create DHT", "error", err)
		// todo: returning (nil, nil) means callers (node.Discovery.Start,
		// bot.RunForever) get a nil routing discovery and will panic on
		// util.Advertise/FindPeers. Return the error or make callers check.
		return
	}
	logger.Success("Create DHT instance")

	// Since v0.42 dht.New does not accept a context: the DHT runs until Close
	// is called, so tie its lifetime to ctx explicitly.
	go func() {
		<-ctx.Done()
		if err := kademlia.Close(); err != nil {
			logger.Fail("failed to close DHT", "error", err)
		}
	}()

	rt = routing.NewRoutingDiscovery(kademlia)

	dhtc := NewDHTConnector(kademlia)
	dhtc.CheckConnectivity(ctx, time.Minute)
	dhtc.WaitDial(ctx)
	dhtc.WaitBootstrap(ctx)

	return
}
