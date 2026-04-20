package node

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/libp2p/go-libp2p/core/discovery"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
	"github.com/libp2p/go-libp2p/p2p/discovery/util"
	"github.com/multiformats/go-multiaddr"
)

const GlobalRoom = "ghost-messenger-global-room"

type Repository interface {
	LoadRooms() ([]string, error)
}

type Discovery struct {
	host    host.Host
	routing *routing.RoutingDiscovery
	repo    Repository

	ctx    context.Context
	cancel context.CancelFunc
}

func NewDiscoveryService(h host.Host, repo Repository) *Discovery {
	d := &Discovery{host: h, repo: repo}
	d.ctx, d.cancel = context.WithCancel(context.Background())
	return d
}

func (d *Discovery) Start() {
	_, d.routing = Announce(d.ctx, d.host)
	go d.KeepAnnouncing()
	go d.findPeersForever()
}

func (d Discovery) Stop() { d.cancel() }

func (d Discovery) KeepAnnouncing() {
	for {
		rooms, err := d.repo.LoadRooms()
		if err != nil {
			sse.NotifyAboutError(fmt.Sprintf("✕ Announcing error: %s", err))
		} else {
			sse.NotifyAboutTech(fmt.Sprintf("⚞ Announcing in rooms: %q", rooms))
			for _, room := range rooms {
				util.Advertise(d.ctx, d.routing, room)
			}
		}
		time.Sleep(10 * time.Minute)
	}
}

func (d Discovery) findPeersForever() {
	sse.NotifyAboutTech("⡽ ⟨SYSTEM⟩ SEARCHING_FOR_PEERS...")

	var botstrap bool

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

			// ignore already connected
			if d.host.Network().Connectedness(p.ID) == network.Connected {
				continue
			}

			p.Addrs = cleanLoopback(p.Addrs)

			if len(p.Addrs) > 0 {
				if err := d.host.Connect(d.ctx, p); err != nil {
					sse.NotifyAboutError(fmt.Sprintf("✕ Connect to peer %s %q", p.ID, p.Addrs))
				} else {
					sse.NotifyAboutTech(fmt.Sprintf("✓ Connect to peer %s %q", p.ID, p.Addrs))
				}
			} else {
				sse.NotifyAboutTech(fmt.Sprintf("◯ Peer %s is offline", p.ID))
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

func isLoopback(addr multiaddr.Multiaddr) bool {
	s := addr.String()
	return strings.Contains(s, "/127.0.0.1/") || strings.Contains(s, "/::1/")
}

func cleanLoopback(addrs []multiaddr.Multiaddr) (filtered []multiaddr.Multiaddr) {
	for _, addr := range addrs {
		if isLoopback(addr) {
			continue
		}
		filtered = append(filtered, addr)
	}
	return
}
