package node

import (
	"context"
	"fmt"
	"time"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/libp2p/go-libp2p/core/discovery"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
)

const GlobalRoom = "ghost-messenger-global-room"

type Discovery struct {
	host    host.Host
	routing *routing.RoutingDiscovery

	ctx    context.Context
	cancel context.CancelFunc
}

func NewDiscoveryService(h host.Host) *Discovery {
	d := &Discovery{host: h}
	d.ctx, d.cancel = context.WithCancel(context.Background())
	return d
}

func (d *Discovery) Start() {
	d.routing = Announce(d.ctx, d.host)
	go d.findPeersForever()
}

func (d Discovery) Stop() { d.cancel() }

func (d Discovery) findPeersForever() {
	sse.NotifyAboutTech("⡽ ⟨SYSTEM⟩ SEARCHING_FOR_PEERS...")

	var botstrap bool
	cache := make(map[peer.ID]struct{})

	findPeers := func() error {
		peers, err := d.routing.FindPeers(d.ctx, GlobalRoom, discovery.Limit(100))
		if err != nil {
			return err
		}

		for p := range peers {
			if !botstrap {
				botstrap = true
				sse.NotifyAboutTech("⢿ [READY] NETWORK_ESTABLISHED")
			}

			// ignore self:
			if p.ID == d.host.ID() {
				continue
			}

			// ignore already found
			if _, ok := cache[p.ID]; ok {
				continue
			}

			if err := d.host.Connect(d.ctx, p); err != nil {
				sse.NotifyAboutError(fmt.Sprintf("✕ Connect to peer %s %q", p.ID, p.Addrs))
			} else {
				cache[p.ID] = struct{}{}
				sse.NotifyAboutTech(fmt.Sprintf("✓ Connect to peer %s %q", p.ID, p.Addrs))
			}
		}
		return nil
	}

	for {
		select {
		case <-d.ctx.Done():
			return
		default:
			if err := findPeers(); err != nil {
				sse.NotifyAboutError("✕ find peers error: " + err.Error())
				continue
			}
		}
		time.Sleep(time.Minute)
	}
}

func (d Discovery) ConnectedPeers() (ids, bots []string) { // todo: change it to normal search
	for _, peer := range d.host.Network().Peers() {
		protocols, err := d.host.Peerstore().GetProtocols(peer)
		if err != nil {
			fmt.Printf("GHOST: GetProtocols error: %s", err.Error())
		}
		for _, proto := range protocols {
			if proto == protocol.StreamID {
				ids = append(ids, peer.String())
			}
			if proto == protocol.BotID {
				bots = append(bots, peer.String())
			}
		}
	}
	return
}
