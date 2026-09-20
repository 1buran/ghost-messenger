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

	"github.com/1buran/ghost-messenger/ghost/core"
)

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
	dispatch        *core.Dispatcher
}

func NewDHTConnector(kademlia *dht.IpfsDHT, dispatch *core.Dispatcher) *dhtConn {
	return &dhtConn{
		kademlia:  kademlia,
		dial:      make(chan struct{}),
		bootstrap: make(chan struct{}),
		dispatch:  dispatch,
	}
}

func (con *dhtConn) FireReady() {
	con.dispatch.Send(NoticeTech{Text: "⢿ [READY] NETWORK_ESTABLISHED"})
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
				con.dispatch.Send(NoticeTech{Text: "⡻ Routing is empty, connect to bootstrap relays required"})
			case <-ctx.Done():
				return
			}

			var wg sync.WaitGroup
			for _, addr := range dht.DefaultBootstrapPeers {
				pi, err := peer.AddrInfoFromP2pAddr(addr)
				if err != nil {
					con.dispatch.Send(NoticeError{Text: "✕ peer.AddrInfoFromP2pAddr error: " + err.Error()})
					continue
				}

				// concurrent connecting:
				p := *pi
				wg.Go(func() {
					if err := con.kademlia.Host().Connect(ctx, p); err != nil {
						con.dispatch.Send(NoticeError{Text: "✕ Dial to public DHT relay failed: " + err.Error()})
					} else {
						con.dispatch.Send(NoticeTech{Text: fmt.Sprintf("✓ Dial to public DHT relay: %q", p.ID)})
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
						con.dispatch.Send(NoticeError{Text: "✕ Bootstrap error: " + err.Error()})
					} else {
						con.dispatch.Send(NoticeTech{Text: "✓ Bootstrap DHT public relays"})
					}
					con.status.Store(int32(bootstapped))
					run = false
				}
			}
		}
	}()
}

func Announce(ctx context.Context, h host.Host, dispatch *core.Dispatcher) (kademlia *dht.IpfsDHT, rt *routing.RoutingDiscovery) {
	var err error
	kademlia, err = dht.New(h, dht.Mode(dht.ModeClient))
	if err != nil {
		dispatch.Send(NoticeError{Text: "✕ Create DHT failed: " + err.Error()})
		// todo: returning (nil, nil) means callers (node.Discovery.Start,
		// bot.RunForever) get a nil routing discovery and will panic on
		// util.Advertise/FindPeers. Return the error or make callers check.
		return
	}
	dispatch.Send(NoticeTech{Text: "✓ Create DHT instance"})

	// Since v0.42 dht.New does not accept a context: the DHT runs until Close
	// is called, so tie its lifetime to ctx explicitly.
	go func() {
		<-ctx.Done()
		if err := kademlia.Close(); err != nil {
			dispatch.Send(NoticeError{Text: "✕ Close DHT failed: " + err.Error()})
		}
	}()

	rt = routing.NewRoutingDiscovery(kademlia)

	dhtc := NewDHTConnector(kademlia, dispatch)
	dhtc.CheckConnectivity(ctx, time.Minute)
	dhtc.WaitDial(ctx)
	dhtc.WaitBootstrap(ctx)

	return
}
