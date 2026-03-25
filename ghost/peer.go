package ghost

import (
	"context"
	"fmt"
	"html"
	"strings"
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"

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

var MyPeerID string
var GlobalHost host.Host

func initPeer(
	roster *contacts.Service,
	priv crypto.PrivKey,
	enableDHT bool,
) {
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
		libp2p.ListenAddrStrings(
			"/ip4/0.0.0.0/tcp/0",
			"/ip4/0.0.0.0/udp/0/quic-v1",
			"/ip6/::/tcp/0",
			"/ip6/::/udp/0/quic-v1",
		),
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
		MyPeerID = "INIT Peer Failure: " + err.Error()
		sse.NotifyAboutError("✕ Peer init error:" + err.Error())
		return
	} else {
		sse.NotifyAboutTech("✓ Peer init")

		GlobalHost = h
		MyPeerID = h.ID().String()

		GlobalHost.SetStreamHandler(streamID, func(s network.Stream) {
			defer s.Close()

			msg, err := ReceiveMessage(s)
			if err != nil {
				sse.NotifyAboutError("recv message error: " + err.Error())
				return
			}

			// Get name of sender:
			sender, ok := roster.Alias(msg.SenderId)
			if !ok { // indicator of first message from stranger
				short := contacts.PeerIDSuffix(msg.SenderId)
				roster.SetShort(msg.SenderId, short)

				sender = contacts.DefaultAlias(short)
				// save the default alias for a while...until the user change it
				roster.SetAlias(msg.SenderId, sender)
			}

			// Process messages depending on their type:
			switch msg.Type {
			case protocol.GhostMessage_MEET:
				// no validation needed cos this is internal channel,
				// the MEET message has sent ONLY after passed validation
				roster.SetAlias(msg.SenderId, msg.Content)
				sse.NotifyAboutMeet(fmt.Sprintf("%s changed name to %s", sender, msg.Content))
			case protocol.GhostMessage_CHAT:
				safeText := strings.ReplaceAll(html.EscapeString(msg.Content), "\n", "<br>")
				sse.NotifyAboutRecv(sender, safeText)
			}
		})
	}

	// start monitoring of contacts
	go func() {
		if err := roster.Load(); err != nil {
			sse.NotifyAboutTech("✕ Load contacts failed: " + err.Error())
		}

		for {
			if MyPeerID != "" {
				break
			}
			time.Sleep(5 * time.Second)
		}

		alias, ok := roster.Alias(MyPeerID)
		if !ok {
			short := contacts.PeerIDSuffix(MyPeerID)
			alias = contacts.DefaultAlias(short)
			roster.SetAlias(MyPeerID, alias)
		}
		roster.SetMeet(alias)

		var buf strings.Builder
		for id, alias := range roster.All() {
			if id != MyPeerID { // filter out self from contact list
				if _, err := fmt.Fprint(&buf,
					htmlpart.Contact(contacts.PeerIDSuffix(id), alias, false)); err != nil {
					fmt.Printf("GHOST: write to buffer error: %s", err)
				}
			}
		}
		if buf.Len() > 0 {
			sse.NotifyAboutContactsUpdate(buf.String())
			buf.Reset()
		}

		for {
			if GlobalHost != nil {
				for _, peer := range GlobalHost.Network().Peers() {
					protocols, err := GlobalHost.Peerstore().GetProtocols(peer)
					if err != nil {
						fmt.Printf("GHOST: GetProtocols error: %s", err.Error())
					}
					for _, proto := range protocols {
						if proto == streamID {
							short := contacts.PeerIDSuffix(peer.String())
							alias, ok := roster.Alias(peer.String())
							if !ok {
								alias = contacts.DefaultAlias(short)
								roster.SetAlias(peer.String(), alias)
								roster.SetShort(peer.String(), short)
							}
							fmt.Fprint(&buf, htmlpart.Contact(short, alias, true))
							break
						}
					}
				}

				if buf.Len() > 0 {
					sse.NotifyAboutContactsUpdate(buf.String())
					buf.Reset()
				}
			}
			time.Sleep(5 * time.Second)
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
			sse.NotifyAboutTech("⟨SYSTEM⟩ SEARCHING_FOR_PEERS...")
			var bootstrap sync.Once
			for {
				peerChan, err := routingDiscovery.FindPeers(ctx, globalRoom)
				if err != nil {
					time.Sleep(time.Minute)
					sse.NotifyAboutError("✕ routingDiscovery.FindPeers error: " + err.Error())
					continue
				}

				for p := range peerChan {
					bootstrap.Do(func() {
						sse.NotifyAboutTech("[READY] NETWORK_ESTABLISHED")
					})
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

func GetPeerID() string { return MyPeerID }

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
