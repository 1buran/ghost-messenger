package node

import (
	"testing"

	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"
)

func TestBootstrapAddrs(t *testing.T) {
	addrs := bootstrapAddrs()
	if got, want := len(addrs), len(dht.DefaultBootstrapPeers)+len(ipniBootstrapAddrs); got != want {
		t.Fatalf("len(bootstrapAddrs()) = %d, want %d", got, want)
	}
	for _, addr := range addrs {
		if _, err := peer.AddrInfoFromString(addr); err != nil {
			t.Errorf("invalid bootstrap address %q: %v", addr, err)
		}
	}
}

func TestFilterAnnouncedAddrs(t *testing.T) {
	t.Parallel()

	public := multiaddr.StringCast("/ip4/84.42.94.7/tcp/1025")
	loopback4 := multiaddr.StringCast("/ip4/127.0.0.1/tcp/43597")
	loopback6 := multiaddr.StringCast("/ip6/::1/udp/45347/quic-v1")

	got := filterAnnouncedAddrs([]multiaddr.Multiaddr{loopback4, public, loopback6})
	if len(got) != 1 || !got[0].Equal(public) {
		t.Fatalf("❌ filterAnnouncedAddrs() = %v, want [%s]", got, public)
	}
}
