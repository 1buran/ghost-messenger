package node

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1buran/ghost-messenger/ghost/sse"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
)

type state int32

const (
	disconnected state = iota
	dialing
	bootstapped
	connected
)

type dhtConn struct {
	ctx             context.Context
	kademlia        *dht.IpfsDHT
	dial, bootstrap chan struct{}
	status          atomic.Int32
}

func NewDHTConnector(ctx context.Context, kademlia *dht.IpfsDHT) *dhtConn {
	return &dhtConn{
		ctx:       ctx,
		kademlia:  kademlia,
		dial:      make(chan struct{}),
		bootstrap: make(chan struct{}),
	}
}

func (con *dhtConn) FireReady()     { sse.NotifyAboutTech("⢿ [READY] NETWORK_ESTABLISHED") }
func (con *dhtConn) FireDial()      { con.dial <- struct{}{} }
func (con *dhtConn) FireBootstrap() { con.bootstrap <- struct{}{} }
func (con *dhtConn) CheckConnectivity(interval time.Duration) {
	go func() {
		for {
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

func (con *dhtConn) WaitDial() {
	go func() {
		for {
			select {
			case <-con.dial:
				sse.NotifyAboutTech("⡻ Routing table is empty. Connecting to bootstrap relays...")
			case <-con.ctx.Done():
				return
			}

			var wg sync.WaitGroup
			for _, addr := range dht.DefaultBootstrapPeers {
				pi, err := peer.AddrInfoFromP2pAddr(addr)
				if err != nil {
					sse.NotifyAboutError("✕ peer.AddrInfoFromP2pAddr error: " + err.Error())
					continue
				}

				// concurrent connecting:
				p := *pi
				wg.Go(func() {
					if err := con.kademlia.Host().Connect(con.ctx, p); err != nil {
						sse.NotifyAboutError("✕ Dial to public DHT relay failed: " + err.Error())
					} else {
						sse.NotifyAboutTech(fmt.Sprintf("✓ Dial to public DHT relay: %q", p.ID))
						con.FireBootstrap()
					}
				})
			}
			wg.Wait()
		}
	}()
}

func (con *dhtConn) WaitBootstrap() {
	go func() {
		ticker := time.NewTicker(10 * time.Second) // debouncer
		defer ticker.Stop()

		var run bool
		for {
			select {
			case <-con.ctx.Done():
				return
			case <-con.bootstrap:
				run = true
			case <-ticker.C:
				if run {
					if err := con.kademlia.Bootstrap(con.ctx); err != nil {
						sse.NotifyAboutError("✕ Bootstrap error: " + err.Error())
					} else {
						sse.NotifyAboutTech("✓ Bootstrap DHT public relays")
					}
					con.status.Store(int32(bootstapped))
					run = false
				}
			}
		}
	}()
}

func Announce(ctx context.Context, h host.Host) (kademlia *dht.IpfsDHT, rt *routing.RoutingDiscovery) {
	var err error
	kademlia, err = dht.New(ctx, h, dht.Mode(dht.ModeClient))
	if err != nil {
		sse.NotifyAboutError("✕ Create DHT failed: " + err.Error())
		return
	}
	sse.NotifyAboutTech("✓ Create DHT instance")

	rt = routing.NewRoutingDiscovery(kademlia)

	dhtc := NewDHTConnector(ctx, kademlia)
	dhtc.CheckConnectivity(time.Minute)
	dhtc.WaitDial()
	dhtc.WaitBootstrap()

	return
}
