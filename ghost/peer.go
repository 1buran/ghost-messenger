package ghost

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/1buran/ghost-messenger/ghost/storage"

	"github.com/libp2p/go-libp2p"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
	"github.com/libp2p/go-libp2p/p2p/discovery/util"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"
	"github.com/multiformats/go-multiaddr"
)

const streamID = "/ghost/chat/1.0.0"
const globalRoom = "ghost-messenger-global-room"

var peerID string
var GlobalHost host.Host

func initPeer(store *storage.Storage, priv crypto.PrivKey, enableDHT bool) {
	// save batery, use max 20 connections
	cm, err := connmgr.NewConnManager(
		10, // Low water mark
		20, // High water mark
		connmgr.WithGracePeriod(time.Minute),
	)
	if err != nil {
		sse.NotifyAboutError("connmgr.NewConnManager error: " + err.Error())
		return
	}

	// base options: listen addresses, connection manager settings
	ops := []libp2p.Option{
		libp2p.ListenAddrStrings("/ip4/0.0.0.0/tcp/0", "/ip4/0.0.0.0/udp/0/quic-v1"),
		libp2p.ConnectionManager(cm),
	}

	if priv != nil {
		ops = append(ops, libp2p.Identity(priv))
	}

	// configure p2p node to able works through interner - use DHT, Hole Punching etc
	if enableDHT {
		sse.NotifyAboutTech("✓ DHT enabled")

		ops = append(ops,
			libp2p.EnableRelay(),
			libp2p.EnableHolePunching(), // NAT (STUN)
			libp2p.ForceReachabilityPrivate(),
		)
	}
	if h, err := libp2p.New(ops...); err != nil {
		peerID = "INIT Peer Failure: " + err.Error()
		sse.NotifyAboutError("✕ Peer init error:" + err.Error())
		return
	} else {
		sse.NotifyAboutTech("✓ Peer init")

		GlobalHost = h
		peerID = h.ID().String()

		GlobalHost.SetStreamHandler(streamID, func(s network.Stream) {
			defer s.Close()

			msg, err := ReceiveMessage(s)
			if err != nil {
				sse.NotifyAboutError("recv message error: " + err.Error())
				return
			}

			sender := GetContactAlias(msg.SenderId)
			switch msg.Type {
			case protocol.GhostMessage_MEET:
				SetContactAlias(store, msg.SenderId, msg.Content)
				sse.NotifyAboutMeet(fmt.Sprintf("%s changed name to %s", sender, msg.Content))
			case protocol.GhostMessage_CHAT:
				sse.NotifyAboutRecv(fmt.Sprintf("[%s]: %s", sender, msg.Content))
			}
		})
	}

	// start monitoring of contacts
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			if GlobalHost == nil {
				continue
			}

			peers := GlobalHost.Network().Peers()
			if len(peers) == 0 {
				sse.NotifyAboutContactsUpdate("<div class='text-[0.6rem] opacity-40 italic'>No peers found...</div>")
				continue
			}

			var peersFound []string
			for _, p := range peers {
				protocols, err := GlobalHost.Peerstore().GetProtocols(p)
				if err != nil {
					fmt.Printf("GHOST: GetProtocols error: %s", err.Error())
				}
				for _, proto := range protocols {
					if proto == streamID {
						peersFound = append(peersFound, p.String())
						break
					}
				}
			}
			var buf strings.Builder
			if len(peersFound) > 0 {
				for _, p := range peersFound {
					fmt.Fprintf(&buf, `<div class="peer-id-box" onclick="selectPeer('%[1]s'); copyToClipboard('%[1]s')"> %[2]s </div>`, p, GetContactAlias(p))
				}
				sse.NotifyAboutContactsUpdate(buf.String())
			} else {
				sse.NotifyAboutContactsUpdate("<div class='text-[0.6rem] opacity-40 italic'>Scanning for peers...</div>")
			}
		}
	}()

	// start peer announcement to public relays:
	if enableDHT {
		ctx := context.Background()
		kademliaDHT, err := dht.New(ctx, GlobalHost)
		if err != nil {
			sse.NotifyAboutError("✕ Create DHT instance error: " + err.Error())
		} else {
			sse.NotifyAboutTech("✓ Create DHT instance")
		}
		if err := kademliaDHT.Bootstrap(ctx); err != nil {
			sse.NotifyAboutError("✕ Connect to public DHT relay error: " + err.Error())
		} else {
			sse.NotifyAboutTech(
				fmt.Sprintf("✓ Connect to public DHT relay: %q", kademliaDHT.Host().Addrs()))
		}

		// connect to public relays
		for _, addr := range dht.DefaultBootstrapPeers {
			pi, err := peer.AddrInfoFromP2pAddr(addr)
			if err != nil {
				sse.NotifyAboutError("✕ peer.AddrInfoFromP2pAddr error: " + err.Error())
			}
			if err := GlobalHost.Connect(ctx, *pi); err != nil {
				sse.NotifyAboutError("✕ Connect to public DHT relay failed: " + err.Error())
			} else {
				sse.NotifyAboutTech(
					fmt.Sprintf("✓ Connect to public DHT relay: %q", pi.ID))
			}
		}

		// our node begins announce self in global table
		routingDiscovery := routing.NewRoutingDiscovery(kademliaDHT)
		util.Advertise(ctx, routingDiscovery, globalRoom)

		go func() {
			for {
				peerChan, err := routingDiscovery.FindPeers(ctx, globalRoom)
				if err != nil {
					time.Sleep(time.Minute)
					sse.NotifyAboutError("✕ routingDiscovery.FindPeers error: " + err.Error())
					continue
				}

				for p := range peerChan {
					if p.ID == GlobalHost.ID() {
						continue
					}
					if err := GlobalHost.Connect(ctx, p); err != nil {
						sse.NotifyAboutError(fmt.Sprintf("✕ Connect to peer %s %q", p.ID, p.Addrs))
					} else {
						sse.NotifyAboutTech(fmt.Sprintf("✓ Connect to peer %s %q", p.ID, p.Addrs))
					}
				}
				time.Sleep(time.Minute)
			}
		}()
	}
}

func GetPeerID() string { return peerID }

func GetP2PPort() int {
	if GlobalHost == nil {
		return 0
	}
	for _, addr := range GlobalHost.Addrs() {
		if p, err := addr.ValueForProtocol(multiaddr.P_TCP); err == nil {
			var port int
			fmt.Sscanf(p, "%d", &port)
			return port
		}
	}
	return 0
}
