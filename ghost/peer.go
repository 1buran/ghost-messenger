package ghost

import (
	"context"
	"fmt"
	"time"

	"github.com/1buran/ghost-messenger/ghost/api"

	"github.com/libp2p/go-libp2p"
	dht "github.com/libp2p/go-libp2p-kad-dht"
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

func initPeer(enableDHT bool) {
	// save batery, use max 20 connections
	cm, err := connmgr.NewConnManager(
		10, // Low water mark
		20, // High water mark
		connmgr.WithGracePeriod(time.Minute),
	)

	// base options: listen addresses, connection manager settings
	ops := []libp2p.Option{
		libp2p.ListenAddrStrings("/ip4/0.0.0.0/tcp/0", "/ip4/0.0.0.0/udp/0/quic-v1"),
		libp2p.ConnectionManager(cm),
	}

	// configure p2p node to able works through interner - use DHT, Hole Punching etc
	if enableDHT {
		ops = append(ops,
			libp2p.EnableRelay(),
			libp2p.EnableHolePunching(), // NAT (STUN)
			libp2p.ForceReachabilityPrivate(),
		)
	}
	if err != nil {
		panic(err) // todo: move to normal error handling
	}

	if h, err := libp2p.New(ops...); err != nil {
		peerID = "INIT Peer Failure: " + err.Error()
		return
	} else {
		GlobalHost = h
		peerID = h.ID().String()

		GlobalHost.SetStreamHandler(streamID, func(s network.Stream) {
			defer s.Close()

			msg, err := ReceiveMessage(s)
			if err != nil {
				return
			}

			sender := GetContactAlias(msg.SenderId)
			switch msg.Type {
			case api.GhostMessage_MEET:
				SetContactAlias(msg.SenderId, msg.Content)
				NotifyAboutMeet(fmt.Sprintf("%s changed name to %s", sender, msg.Content))
			case api.GhostMessage_CHAT:
				NotifyAboutRecv(fmt.Sprintf("[%s]: %s", sender, msg.Content))
			}
		})
	}

	// start peer announcement to public relays:
	if enableDHT {
		ctx := context.Background()
		kademliaDHT, _ := dht.New(ctx, GlobalHost)
		kademliaDHT.Bootstrap(ctx)

		// connect to public relays
		for _, addr := range dht.DefaultBootstrapPeers {
			pi, _ := peer.AddrInfoFromP2pAddr(addr)
			GlobalHost.Connect(ctx, *pi)
		}

		// our node begins announce self in global table
		routingDiscovery := routing.NewRoutingDiscovery(kademliaDHT)
		util.Advertise(ctx, routingDiscovery, globalRoom)

		go func() {
			for {
				peerChan, err := routingDiscovery.FindPeers(ctx, globalRoom)
				if err != nil {
					time.Sleep(time.Minute)
					continue
				}

				for p := range peerChan {
					if p.ID == GlobalHost.ID() {
						continue
					}
					GlobalHost.Connect(ctx, p)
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
