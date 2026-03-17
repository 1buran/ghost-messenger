package ghost

import (
	"context"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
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

			buf := make([]byte, 1024)
			n, err := s.Read(buf)
			if err != nil {
				s.Reset()
				return
			}
			messageChan <- fmt.Sprintf("[%s]: %s\n", s.Conn().RemotePeer().ShortString(),
				string(buf[:n]))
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

func SendMessage(peerIDStr string, msg string) string {
	id, err := peer.Decode(peerIDStr)
	if err != nil {
		return "peer.Decode erorr: " + err.Error()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	s, err := GlobalHost.NewStream(ctx, id, streamID)
	if err != nil {
		return "NewStream error: " + err.Error()
	}
	defer s.Close()

	_, err = s.Write([]byte(msg))
	if err != nil {
		return "write error: " + err.Error()
	}

	return "OK"
}
