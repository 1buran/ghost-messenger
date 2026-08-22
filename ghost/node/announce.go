package node

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
)

// Notifier is the UI notification contract used by the DHT/discovery code.
type Notifier interface {
	NotifyError(text string)
	NotifyTech(text string)
}

type state int32

const (
	disconnected state = iota
	dialing
	bootstapped
	connected
)

type dhtConn struct {
	kademlia        *dht.IpfsDHT
	dial, bootstrap chan struct{}
	status          atomic.Int32
	notify          Notifier
}

func NewDHTConnector(kademlia *dht.IpfsDHT, notifier Notifier) *dhtConn {
	return &dhtConn{
		kademlia:  kademlia,
		dial:      make(chan struct{}),
		bootstrap: make(chan struct{}),
		notify:    notifier,
	}
}

func (con *dhtConn) FireReady() {
	con.notify.NotifyTech("⢿ [READY] NETWORK_ESTABLISHED")
}
func (con *dhtConn) FireDial()      { con.dial <- struct{}{} }
func (con *dhtConn) FireBootstrap() { con.bootstrap <- struct{}{} }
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
				con.notify.NotifyTech("⡻ Routing is empty, connect to bootstrap relays required")
			case <-ctx.Done():
				return
			}

			var wg sync.WaitGroup
			for _, addr := range dht.DefaultBootstrapPeers {
				pi, err := peer.AddrInfoFromP2pAddr(addr)
				if err != nil {
					con.notify.NotifyError("✕ peer.AddrInfoFromP2pAddr error: " + err.Error())
					continue
				}

				// concurrent connecting:
				p := *pi
				wg.Go(func() {
					if err := con.kademlia.Host().Connect(ctx, p); err != nil {
						con.notify.NotifyError("✕ Dial to public DHT relay failed: " + err.Error())
					} else {
						con.notify.NotifyTech(fmt.Sprintf("✓ Dial to public DHT relay: %q", p.ID))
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
						con.notify.NotifyError("✕ Bootstrap error: " + err.Error())
					} else {
						con.notify.NotifyTech("✓ Bootstrap DHT public relays")
					}
					con.status.Store(int32(bootstapped))
					run = false
				}
			}
		}
	}()
}

func Announce(ctx context.Context, h host.Host, notifier Notifier) (kademlia *dht.IpfsDHT, rt *routing.RoutingDiscovery) {
	var err error
	kademlia, err = dht.New(ctx, h, dht.Mode(dht.ModeClient))
	if err != nil {
		notifier.NotifyError("✕ Create DHT failed: " + err.Error())
		// todo: returning (nil, nil) means callers (node.Discovery.Start,
		// bot.RunForever) get a nil routing discovery and will panic on
		// util.Advertise/FindPeers. Return the error or make callers check.
		return
	}
	notifier.NotifyTech("✓ Create DHT instance")

	rt = routing.NewRoutingDiscovery(kademlia)

	dhtc := NewDHTConnector(kademlia, notifier)
	dhtc.CheckConnectivity(ctx, time.Minute)
	dhtc.WaitDial(ctx)
	dhtc.WaitBootstrap(ctx)

	return
}
