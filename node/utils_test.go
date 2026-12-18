package node

import (
	"context"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"
)

func TestListenAddrsForIPs(t *testing.T) {
	t.Parallel()

	got := listenAddrsForIPs([]net.IP{
		net.ParseIP("192.168.4.21"),
		net.ParseIP("2001:db8::1"),
	}, 4000)
	want := []string{
		"/ip4/192.168.4.21/tcp/4000",
		"/ip4/192.168.4.21/udp/4000/quic-v1",
		"/ip6/2001:db8::1/tcp/4000",
		"/ip6/2001:db8::1/udp/4000/quic-v1",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("❌ listenAddrsForIPs() = %v, want %v", got, want)
	}
}

func TestHostListenAddrsWithoutIPv6(t *testing.T) {
	t.Parallel()

	for _, addr := range hostListenAddrs(context.Background(), false, 0) {
		if strings.Contains(addr, "/ip6/") {
			t.Fatalf("❌ hostListenAddrs(ipv6=false) returned an IPv6 address: %s", addr)
		}
	}
}

func TestNewHostWithoutIPv6HasNoIPv6Addrs(t *testing.T) {
	t.Parallel()

	h, err := NewHostWithOptions(newTestKey(t), false, HostOptions{})
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	for _, addr := range h.Addrs() {
		if strings.Contains(addr.String(), "/ip6/") {
			t.Fatalf("❌ NewHostWithOptions(ipv6=false) advertises IPv6 address %s", addr)
		}
	}
}

func TestNewHostUsesPortRange(t *testing.T) {
	t.Parallel()

	h, err := NewHostWithOptions(newTestKey(t), false, HostOptions{
		NATPortMap: false,
		PortStart:  4000,
		PortCount:  100,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	for _, addr := range h.Addrs() {
		port, err := addr.ValueForProtocol(multiaddr.P_TCP)
		if err == nil {
			n, err := strconv.Atoi(port)
			if err != nil || n < 4000 || n > 4099 {
				t.Fatalf("❌ TCP address %s is outside the configured range", addr)
			}
		}
		port, err = addr.ValueForProtocol(multiaddr.P_UDP)
		if err == nil {
			n, err := strconv.Atoi(port)
			if err != nil || n < 4000 || n > 4099 {
				t.Fatalf("❌ UDP address %s is outside the configured range", addr)
			}
		}
	}
}

func TestParseRelay(t *testing.T) {
	t.Parallel()

	info, err := ParseRelay("")
	if err != nil {
		t.Fatal("❌", err)
	}
	if info.ID != "" || len(info.Addrs) != 0 {
		t.Fatalf("❌ ParseRelay(\"\") = %+v, want zero AddrInfo", info)
	}

	relayID, err := peer.IDFromPrivateKey(newTestKey(t))
	if err != nil {
		t.Fatal("❌", err)
	}
	raw := " /ip4/203.0.113.10/tcp/4001/p2p/" + relayID.String() + "\n"
	info, err = ParseRelay(raw)
	if err != nil {
		t.Fatal("❌", err)
	}
	if info.ID != relayID || len(info.Addrs) != 1 {
		t.Fatalf("❌ ParseRelay() = %+v, want peer %s and one address", info, relayID)
	}
	if got := info.Addrs[0].String(); got != "/ip4/203.0.113.10/tcp/4001" {
		t.Fatalf("❌ relay address = %q, want /ip4/203.0.113.10/tcp/4001", got)
	}

	dnsRaw := "/dns4/relay.example/tcp/4001/p2p/" + relayID.String()
	if _, err := ParseRelay(dnsRaw); err != nil {
		t.Fatalf("❌ ParseRelay(%q) failed: %v", dnsRaw, err)
	}

	for _, raw := range []string{
		"not-a-relay",
		"/ip4/203.0.113.10/tcp/4001",
		"/memory/123/p2p/" + relayID.String(),
	} {
		if _, err := ParseRelay(raw); err == nil {
			t.Fatalf("❌ ParseRelay(%q) succeeded, want error", raw)
		}
	}
}

func TestParseRelaysAndRelayAddrInfos(t *testing.T) {
	t.Parallel()

	relayID, err := peer.IDFromPrivateKey(newTestKey(t))
	if err != nil {
		t.Fatal("❌", err)
	}
	raw := strings.Join([]string{
		"/dns4/frank.jo3.org/tcp/4001/p2p/" + relayID.String(),
		"/dns4/frank.jo3.org/udp/4001/quic-v1/p2p/" + relayID.String(),
		"/dns4/frank.jo3.org/tcp/8443/tls/ws/p2p/" + relayID.String(),
		"/dns4/frank.jo3.org/tcp/4001/p2p/" + relayID.String(),
	}, "\n")
	relays, err := ParseRelays(raw)
	if err != nil {
		t.Fatal("❌", err)
	}
	wantAddrs := []string{
		"/dns4/frank.jo3.org/tcp/4001",
		"/dns4/frank.jo3.org/udp/4001/quic-v1",
		"/dns4/frank.jo3.org/tcp/8443/tls/ws",
	}
	if len(relays) != 1 || !slices.Equal(relays[relayID.String()], wantAddrs) {
		t.Fatalf("❌ ParseRelays() = %v, want one relay with %v", relays, wantAddrs)
	}

	infos, err := RelayAddrInfos(relays)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(infos) != 1 || infos[0].ID != relayID || len(infos[0].Addrs) != len(wantAddrs) {
		t.Fatalf("❌ RelayAddrInfos() = %v, want one peer with %d addrs", infos, len(wantAddrs))
	}
	for i, want := range wantAddrs {
		if got := infos[0].Addrs[i].String(); got != want {
			t.Fatalf("❌ relay addr %d = %q, want %q", i, got, want)
		}
	}

	relayID2, err := peer.IDFromPrivateKey(newTestKey(t))
	if err != nil {
		t.Fatal("❌", err)
	}
	raw += "\n/ip4/203.0.113.20/tcp/4001/p2p/" + relayID2.String()
	relays, err = ParseRelays(raw)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(relays) != 2 {
		t.Fatalf("❌ ParseRelays() with two relays = %v, want 2 entries", relays)
	}

	empty, err := ParseRelays(" \n\t ")
	if err != nil || len(empty) != 0 {
		t.Fatalf("❌ ParseRelays(empty) = (%v, %v), want empty", empty, err)
	}
	tooMany := strings.Repeat("/ip4/203.0.113.10/tcp/4001/p2p/"+relayID.String()+"\n", maxRelayAddrs+1)
	if _, err := ParseRelays(tooMany); err == nil {
		t.Fatal("❌ ParseRelays(too many) succeeded, want error")
	}
	if _, err := ParseRelays("not-a-relay"); err == nil {
		t.Fatal("❌ ParseRelays(invalid) succeeded, want error")
	}
	if _, err := RelayAddrInfos(map[string][]string{"bad": {"/ip4/203.0.113.10/tcp/4001"}}); err == nil {
		t.Fatal("❌ RelayAddrInfos(invalid peer) succeeded, want error")
	}
}

func TestNewHostWithRelay(t *testing.T) {
	t.Parallel()

	relayID, err := peer.IDFromPrivateKey(newTestKey(t))
	if err != nil {
		t.Fatal("❌", err)
	}
	h, err := NewHostWithOptions(newTestKey(t), false, HostOptions{
		NATPortMap: false,
		Relays: map[string][]string{
			relayID.String(): {"/ip4/127.0.0.1/tcp/1"},
		},
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = h.Close() })
}

func TestNewHostReservesStaticRelay(t *testing.T) {
	t.Parallel()

	relay, err := libp2p.New(
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
		libp2p.EnableRelayService(),
		libp2p.ForceReachabilityPublic(),
		libp2p.AddrsFactory(func(addrs []multiaddr.Multiaddr) []multiaddr.Multiaddr {
			filtered := make([]multiaddr.Multiaddr, 0, len(addrs))
			for _, addr := range addrs {
				s := addr.String()
				if strings.HasPrefix(s, "/ip4/127.0.0.1/") {
					filtered = append(filtered, multiaddr.StringCast(
						"/dns/libp2p.internal"+strings.TrimPrefix(s, "/ip4/127.0.0.1")))
					continue
				}
				filtered = append(filtered, addr)
			}
			return filtered
		}),
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = relay.Close() })

	var relayAddr string
	for _, addr := range relay.Network().ListenAddresses() {
		if strings.HasPrefix(addr.String(), "/ip4/127.0.0.1/tcp/") {
			relayAddr = addr.String()
			break
		}
	}
	if relayAddr == "" {
		t.Fatalf("❌ relay has no loopback TCP listen address: %v", relay.Network().ListenAddresses())
	}
	h, err := NewHostWithOptions(newTestKey(t), false, HostOptions{
		NATPortMap: false,
		Relays: map[string][]string{
			relay.ID().String(): {
				"/ip4/127.0.0.1/tcp/1",
				"/ip4/127.0.0.1/udp/1/quic-v1",
				relayAddr,
			},
		},
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, addr := range h.Addrs() {
			if strings.Contains(addr.String(), "/p2p-circuit") {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("❌ host did not reserve the static relay %s; addrs: %v", relayAddr, h.Addrs())
}
