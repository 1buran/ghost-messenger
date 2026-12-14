package node

import (
	"testing"

	"github.com/libp2p/go-libp2p/core/peer"
	p2pprotocol "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestDiscoverySupportsBot(t *testing.T) {
	t.Parallel()

	host := newTestHost(t, newTestKey(t))
	discovery := &Discovery{host: host}

	botID, err := peer.IDFromPrivateKey(newTestKey(t))
	if err != nil {
		t.Fatal("❌", err)
	}
	node := types.PeerID(botID.String())

	if discovery.SupportsBot(node) {
		t.Fatal("❌ unknown protocol reported as a bot protocol")
	}
	if err := host.Peerstore().AddProtocols(botID, p2pprotocol.ID(protocol.BotProtocolID)); err != nil {
		t.Fatal("❌", err)
	}
	if !discovery.SupportsBot(node) {
		t.Fatal("❌ bot protocol not detected in the peerstore")
	}
	if discovery.SupportsBot("not-a-peer-id") {
		t.Fatal("❌ malformed peer id reported as a bot")
	}
}
