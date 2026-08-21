package node

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p/core/discovery"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
	"github.com/libp2p/go-libp2p/p2p/discovery/util"
	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/1buran/ghost-messenger/ghost/types"
)

const GlobalRoom = "ghost-messenger-global-room"

type Repository interface {
	LoadRooms() ([]string, error)
	AliasPeer(id types.PeerID) string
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
	rooms, err := d.repo.LoadRooms()
	if err != nil {
		sse.NotifyAboutError(fmt.Sprintf("✕ Announcing error: %s", err))
	} else {
		sse.NotifyAboutTech(fmt.Sprintf("⚞ Announcing rooms: %q", rooms))
		for _, room := range rooms {
			util.Advertise(d.ctx, d.routing, room)
		}
	}
}

func (d Discovery) findPeersForever() {
	sse.NotifyAboutTech("⡽ ⟨SYSTEM⟩ SEARCHING_FOR_PEERS...")

	findPeers := func(networks, networks6 []*net.IPNet) error {
		peers, err := d.routing.FindPeers(d.ctx, GlobalRoom, discovery.Limit(100))
		if err != nil {
			return err
		}

		for p := range peers {
			// ignore self:
			if p.ID == d.host.ID() {
				continue
			}

			// ignore already connected
			if d.host.Network().Connectedness(p.ID) == network.Connected {
				continue
			}

			// ignore localhost and unreachable local networks
			p.Addrs = multiaddr.FilterAddrs(p.Addrs,
				isNotLoopback,
				isNotUnreachable(networks),
				isNotUnreachableIPv6(networks6))

			alias := d.repo.AliasPeer(types.PeerID(p.ID.String()))
			if len(p.Addrs) > 0 {
				if err := d.host.Connect(d.ctx, p); err != nil {
					sse.NotifyAboutError(fmt.Sprintf("✕ Connect to %s %q", alias, p.Addrs))
				} else {
					sse.NotifyAboutTech(fmt.Sprintf("✓ Connect to %s %q", alias, p.Addrs))
				}
			} else {
				sse.NotifyAboutTech(fmt.Sprintf("◯ Peer %s is offline", alias))
			}
		}
		return nil
	}

	for {
		select {
		case <-d.ctx.Done():
			return
		default:
			if err := findPeers(DeviceNetworks(), DeviceNetworksIPv6()); err != nil {
				sse.NotifyAboutError("✕ find peers error: " + err.Error())
				continue
			}
		}
		time.Sleep(time.Minute)
	}
}

func (d Discovery) ConnectedPeers() (peers, bots []types.PeerID) { // todo: change it to normal search
	for _, peer := range d.host.Network().Peers() {
		protocols, err := d.host.Peerstore().GetProtocols(peer)
		if err != nil {
			fmt.Printf("GHOST: GetProtocols error: %s", err.Error())
		}
		for _, proto := range protocols {
			if proto == protocol.StreamID {
				peers = append(peers, types.PeerID(peer.String()))
			}
			if proto == protocol.BotID {
				bots = append(bots, types.PeerID(peer.String()))
			}
		}
	}
	return
}

func isNotLoopback(addr multiaddr.Multiaddr) bool {
	s := addr.String()
	return !strings.Contains(s, "/127.0.0.1/") && !strings.Contains(s, "/::1/")
}

func isNotUnreachable(networks []*net.IPNet) func(addrs multiaddr.Multiaddr) bool {
	return func(addr multiaddr.Multiaddr) bool {
		var ipStr string
		parts := strings.Split(addr.String(), "/")
		for i, p := range parts {
			if p == "ip4" && i+1 < len(parts) {
				ipStr = parts[i+1]
				break
			}
		}

		if ipStr == "" {
			// IPv6 address, we do not filter them at all,
			// in 99% cases this is public (internet) address.
			// Also it may special p2p addresses.
			return true
		}

		ip := net.ParseIP(ipStr)
		if ip == nil {
			return false // bad(malformed) address
		}

		if ip.IsPrivate() {
			for _, nw := range networks {
				if nw.Contains(ip) {
					return true
				}
			}
			return false
		}

		return true // internet(public) ip address
	}
}

func isNotUnreachableIPv6(networks []*net.IPNet) func(multiaddr.Multiaddr) bool {
	return func(addr multiaddr.Multiaddr) bool {
		var ipStr string
		parts := strings.Split(addr.String(), "/")
		for i, p := range parts {
			if p == "ip6" && i+1 < len(parts) {
				ipStr = parts[i+1]
				break
			}
		}

		if ipStr == "" {
			return true // not IPv6, skip it
		}

		ip := net.ParseIP(ipStr)
		if ip == nil {
			return false
		}

		// Filter out Link-Local (fe80::) cos they are not routed
		if ip.IsLinkLocalUnicast() {
			return false
		}

		// Unique Local Addresses (ULA)
		if ip.IsPrivate() {
			for _, nw := range networks {
				if nw.Contains(ip) {
					return true
				}
			}
			return false
		}

		return true // internet(global) IPv6 address
	}
}
