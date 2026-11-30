package pairing

import (
	"slices"
	"testing"

	"github.com/multiformats/go-multiaddr"
)

func TestSelectTokenAddrsPrunesUnreachableAndDuplicates(t *testing.T) {
	t.Parallel()

	got := selectTokenAddrs(mustTokenAddrs(t,
		"/ip4/108.165.174.57/tcp/37857",
		"/ip4/127.0.0.1/tcp/35557",
		"/ip4/127.0.0.1/udp/52135/quic-v1",
		"/ip4/192.168.4.21/tcp/35557",
		"/ip4/192.168.4.21/tcp/37857",
		"/ip4/192.168.4.21/udp/47496/quic-v1",
		"/ip4/192.168.4.21/udp/52135/quic-v1",
		"/ip6/::1/tcp/36895",
		"/ip6/::1/udp/50942/quic-v1",
		"/ip6/fe80::1/tcp/4001",
		"/ip4/169.254.1.1/tcp/4001",
		"/ip4/0.0.0.0/tcp/4001",
	))
	want := []string{
		"/ip4/108.165.174.57/tcp/37857",
		"/ip4/192.168.4.21/tcp/35557",
		"/ip4/192.168.4.21/udp/47496/quic-v1",
	}
	if !slices.Equal(tokenAddrStrings(got), want) {
		t.Fatalf("❌ selectTokenAddrs() = %v, want %v", tokenAddrStrings(got), want)
	}
}

func TestSelectTokenAddrsCapsPaths(t *testing.T) {
	t.Parallel()

	got := selectTokenAddrs(mustTokenAddrs(t,
		"/ip4/1.1.1.1/tcp/1",
		"/ip4/2.2.2.2/tcp/2",
		"/ip4/3.3.3.3/tcp/3",
		"/ip4/4.4.4.4/tcp/4",
		"/ip4/5.5.5.5/tcp/5",
	))
	want := []string{
		"/ip4/1.1.1.1/tcp/1",
		"/ip4/2.2.2.2/tcp/2",
		"/ip4/3.3.3.3/tcp/3",
		"/ip4/4.4.4.4/tcp/4",
	}
	if !slices.Equal(tokenAddrStrings(got), want) {
		t.Fatalf("❌ selectTokenAddrs() = %v, want %v", tokenAddrStrings(got), want)
	}
}

func TestSelectTokenAddrsKeepsLoopbackFallback(t *testing.T) {
	t.Parallel()

	got := selectTokenAddrs(mustTokenAddrs(t,
		"/ip4/127.0.0.1/tcp/4001",
		"/ip4/127.0.0.1/udp/4001/quic-v1",
	))
	want := []string{
		"/ip4/127.0.0.1/tcp/4001",
		"/ip4/127.0.0.1/udp/4001/quic-v1",
	}
	if !slices.Equal(tokenAddrStrings(got), want) {
		t.Fatalf("❌ selectTokenAddrs() = %v, want %v", tokenAddrStrings(got), want)
	}
}

func mustTokenAddrs(t *testing.T, raw ...string) []multiaddr.Multiaddr {
	t.Helper()

	addrs := make([]multiaddr.Multiaddr, 0, len(raw))
	for _, value := range raw {
		addr, err := multiaddr.NewMultiaddr(value)
		if err != nil {
			t.Fatalf("❌ invalid test multiaddr %q: %v", value, err)
		}
		addrs = append(addrs, addr)
	}
	return addrs
}

func tokenAddrStrings(addrs []multiaddr.Multiaddr) []string {
	out := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		out = append(out, addr.String())
	}
	return out
}
