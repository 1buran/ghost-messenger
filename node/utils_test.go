package node

import (
	"net"
	"slices"
	"testing"
)

func TestListenAddrsForIPs(t *testing.T) {
	t.Parallel()

	got := listenAddrsForIPs([]net.IP{
		net.ParseIP("192.168.4.21"),
		net.ParseIP("2001:db8::1"),
	})
	want := []string{
		"/ip4/192.168.4.21/tcp/0",
		"/ip4/192.168.4.21/udp/0/quic-v1",
		"/ip6/2001:db8::1/tcp/0",
		"/ip6/2001:db8::1/udp/0/quic-v1",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("❌ listenAddrsForIPs() = %v, want %v", got, want)
	}
}
