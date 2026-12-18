package domain

import (
	"slices"
	"testing"
)

func TestValidateNetwork(t *testing.T) {
	t.Parallel()

	valid := Network{PortStart: 4000, PortCount: 100}
	if err := ValidateNetwork(valid); err != nil {
		t.Fatalf("❌ ValidateNetwork(%+v) failed: %v", valid, err)
	}
	if got := valid.PortEnd(); got != 4099 {
		t.Fatalf("❌ PortEnd() = %d, want 4099", got)
	}

	for _, network := range []Network{
		{PortStart: 80, PortCount: 100},
		{PortStart: 1024, PortCount: 0},
		{PortStart: 1024, PortCount: MaxPortCount + 1},
		{PortStart: MaxPort, PortCount: 2},
	} {
		if err := ValidateNetwork(network); err == nil {
			t.Fatalf("❌ ValidateNetwork(%+v) succeeded, want error", network)
		}
	}
}

func TestNetworkEqualAndRelayLines(t *testing.T) {
	t.Parallel()

	peerB := "12D3KooWBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	peerA := "12D3KooWAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	a := Network{PortStart: 4000, PortCount: 100, Relays: map[string][]string{
		peerB: {"/dns4/b.example/tcp/4001"},
		peerA: {"/dns4/a.example/tcp/4001", "/dns4/a.example/udp/4001/quic-v1"},
	}}
	b := Network{PortStart: 4000, PortCount: 100, Relays: map[string][]string{
		peerA: {"/dns4/a.example/tcp/4001", "/dns4/a.example/udp/4001/quic-v1"},
		peerB: {"/dns4/b.example/tcp/4001"},
	}}
	if !a.Equal(b) {
		t.Fatal("❌ Equal() = false for identical network settings")
	}
	b.Relays[peerA] = []string{"/dns4/a.example/tcp/4001"}
	if a.Equal(b) {
		t.Fatal("❌ Equal() = true for different relay lists")
	}

	want := []string{
		"/dns4/a.example/tcp/4001/p2p/" + peerA,
		"/dns4/a.example/udp/4001/quic-v1/p2p/" + peerA,
		"/dns4/b.example/tcp/4001/p2p/" + peerB,
	}
	if got := a.RelayLines(); !slices.Equal(got, want) {
		t.Fatalf("❌ RelayLines() = %v, want %v", got, want)
	}
}
