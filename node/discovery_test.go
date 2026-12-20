package node

import (
	"context"
	"fmt"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	p2pprotocol "github.com/libp2p/go-libp2p/core/protocol"
	"github.com/multiformats/go-multiaddr"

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

func TestFilterDialAddrs(t *testing.T) {
	t.Parallel()

	public := multiaddr.StringCast("/ip4/84.42.94.7/tcp/1025")
	loopback4 := multiaddr.StringCast("/ip4/127.0.0.1/tcp/43597")
	loopback6 := multiaddr.StringCast("/ip6/::1/udp/45347/quic-v1")

	got := filterDialAddrs(context.Background(), []multiaddr.Multiaddr{loopback4, public, loopback6})
	if len(got) != 1 || !got[0].Equal(public) {
		t.Fatalf("❌ filterDialAddrs() = %v, want [%s]", got, public)
	}

	onlyLoopback := filterDialAddrs(context.Background(), []multiaddr.Multiaddr{loopback4, loopback6})
	if len(onlyLoopback) != 2 {
		t.Fatalf("❌ filterDialAddrs(loopback only) = %v, want both loopback addresses", onlyLoopback)
	}
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		attempts int
		want     time.Duration
	}{
		{attempts: 1, want: 2 * time.Minute},
		{attempts: 2, want: 4 * time.Minute},
		{attempts: 3, want: 8 * time.Minute},
		{attempts: 4, want: maxRetryInterval},
		{attempts: 10, want: maxRetryInterval},
	} {
		if got := retryDelay(tc.attempts); got != tc.want {
			t.Fatalf("❌ retryDelay(%d) = %v, want %v", tc.attempts, got, tc.want)
		}
	}
}

func TestDiscoveryDialReplacesPeerstore(t *testing.T) {
	t.Parallel()

	from := newTestHost(t, newTestKey(t))
	to := newTestHost(t, newTestKey(t))
	stale := multiaddr.StringCast("/ip4/127.0.0.1/tcp/1")
	from.Peerstore().AddAddrs(
		to.ID(),
		append([]multiaddr.Multiaddr{stale}, to.Addrs()...),
		peerstore.TempAddrTTL,
	)

	discovery := &Discovery{host: from}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := discovery.dial(ctx, to.ID(), to.Addrs()); err != nil {
		t.Fatalf("❌ dial() error = %v", err)
	}
	if slices.ContainsFunc(from.Peerstore().Addrs(to.ID()), stale.Equal) {
		t.Fatalf("❌ stale peerstore address %s survived dial()", stale)
	}
}

type testDiscoveryRepo struct{}

func (testDiscoveryRepo) LoadRooms() ([]string, error)    { return nil, nil }
func (testDiscoveryRepo) AliasPeer(types.PeerID) string   { return "" }
func (testDiscoveryRepo) ContactExists(types.PeerID) bool { return true }
func (testDiscoveryRepo) AccountNode(types.PeerID) bool   { return false }

func TestConnectPeersBackoff(t *testing.T) {
	t.Parallel()

	host := newTestHost(t, newTestKey(t))
	discovery, err := NewDiscoveryService(host, testDiscoveryRepo{}, func([]types.PeerID) {})
	if err != nil {
		t.Fatal("❌", err)
	}

	remoteID, err := peer.IDFromPrivateKey(newTestKey(t))
	if err != nil {
		t.Fatal("❌", err)
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("❌", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	info := peer.AddrInfo{
		ID:    remoteID,
		Addrs: []multiaddr.Multiaddr{multiaddr.StringCast(fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", port))},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	discovery.ConnectPeers(ctx, []peer.AddrInfo{info})
	state, ok := discovery.retries[remoteID]
	if !ok || state.attempts != 1 {
		t.Fatalf("❌ retries after failed dial = %+v, want one attempt", state)
	}
	if state.next.Before(time.Now().Add(time.Minute)) {
		t.Fatalf("❌ next retry %v is too soon", state.next)
	}

	discovery.ConnectPeers(ctx, []peer.AddrInfo{info})
	if got := discovery.retries[remoteID]; got.attempts != 1 {
		t.Fatalf("❌ retries during backoff = %+v, want unchanged state", got)
	}
}
