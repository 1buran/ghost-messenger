package node

import (
	"context"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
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

func TestDiscoveryConnectUsesKnownAddrs(t *testing.T) {
	t.Parallel()

	from := newTestHost(t, newTestKey(t))
	to := newTestHost(t, newTestKey(t))
	from.Peerstore().AddAddrs(to.ID(), to.Addrs(), peerstore.TempAddrTTL)

	discovery := &Discovery{host: from}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	node := types.PeerID(to.ID().String())
	if err := discovery.Connect(ctx, node); err != nil {
		t.Fatalf("❌ Connect() error = %v", err)
	}
	if got := from.Network().Connectedness(to.ID()); got != network.Connected {
		t.Fatalf("❌ Connectedness() = %v, want Connected", got)
	}
	if err := discovery.Connect(ctx, node); err != nil {
		t.Fatalf("❌ repeated Connect() error = %v", err)
	}
}
