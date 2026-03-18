package ghost

import (
	"fmt"

	"github.com/1buran/ghost-messenger/ghost/api"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/multiformats/go-multiaddr"
)

const streamID = "/ghost/chat/1.0.0"

var peerID string
var GlobalHost host.Host

func initPeer() {
	if h, err := libp2p.New(libp2p.ListenAddrStrings("/ip4/0.0.0.0/tcp/0")); err != nil {
		peerID = "INIT Peer Failure: " + err.Error()
	} else {
		GlobalHost = h
		peerID = h.ID().String()

		GlobalHost.SetStreamHandler(streamID, func(s network.Stream) {
			defer s.Close()

			msg, err := ReceiveMessage(s)
			if err != nil {
				return
			}

			if msg.Type == api.GhostMessage_CHAT {
				messageChan <- fmt.Sprintf("[%s]: %s\n", msg.SenderId[:8], msg.Content)
			}
		})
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
