package node

import (
	"testing"

	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/peer"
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
