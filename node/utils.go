package node

import (
	"context"
	"fmt"
	"net"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/multiformats/go-multiaddr"
)

func ExtractPort(h host.Host) (port int) {
	if h != nil {
		for _, addr := range h.Addrs() {
			if p, err := addr.ValueForProtocol(multiaddr.P_TCP); err == nil {
				_, _ = fmt.Sscanf(p, "%d", &port)
				return
			}
		}
	}
	return
}

var (
	ipv4Probes = []string{
		"8.8.8.8:80",         // Internet
		"10.255.255.255:80",  // Class A
		"172.31.255.255:80",  // Class B
		"192.168.255.255:80", // Class C
	}
	ipv6Probes = []string{
		"[2001:4860:4860::8888]:80", // Internet (global)
		"[ff02::1]:80",              // All Nodes Multicast (local)
	}
)

// deviceIPs returns the local addresses the OS uses to reach the probes. It is
// the Android-safe replacement for net.InterfaceAddrs: interface enumeration is
// restricted for apps there, so libp2p resolves the wildcard listeners to
// loopback and the node advertises no LAN address.
func deviceIPs(ctx context.Context, probes []string) []net.IP {
	ips := make([]net.IP, 0, len(probes))
	seen := make(map[string]bool, len(probes))
	var d net.Dialer
	for _, host := range probes {
		conn, err := d.DialContext(ctx, "udp", host)
		if err != nil {
			continue // network is unreachable, skip it
		}
		localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
		_ = conn.Close()
		if !ok {
			continue
		}

		ip := localAddr.IP
		// The swarm rejects IPv6 link-local addresses, which also need a zone
		// to dial; IPv4 link-local addresses can still work on a shared link.
		if ip == nil || ip.IsLoopback() || ip.IsUnspecified() ||
			(ip.To4() == nil && ip.IsLinkLocalUnicast()) {
			continue
		}
		if seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		ips = append(ips, ip)
	}
	return ips
}

func DeviceNetworks(ctx context.Context) []*net.IPNet {
	ips := deviceIPs(ctx, ipv4Probes)
	networks := make([]*net.IPNet, 0, len(ips))
	for _, ip := range ips {
		mask := ip.DefaultMask()
		networks = append(networks, &net.IPNet{
			IP:   ip.Mask(mask), // convert IP address to Network address
			Mask: mask,
		})
	}
	return networks
}

func DeviceNetworksIPv6(ctx context.Context) []*net.IPNet {
	ips := deviceIPs(ctx, ipv6Probes)
	networks := make([]*net.IPNet, 0, len(ips))
	for _, ip := range ips {
		if ip.To4() != nil {
			continue
		}
		mask := net.CIDRMask(64, 128)
		networks = append(networks, &net.IPNet{
			IP:   ip.Mask(mask),
			Mask: mask,
		})
	}
	return networks
}

// listenAddrsForIPs formats explicit listen addresses for deviceIPs results.
func listenAddrsForIPs(ips []net.IP) []string {
	addrs := make([]string, 0, len(ips)*2)
	for _, ip := range ips {
		prefix := "ip4"
		if ip.To4() == nil {
			prefix = "ip6"
		}
		addrs = append(addrs,
			"/"+prefix+"/"+ip.String()+"/tcp/0",
			"/"+prefix+"/"+ip.String()+"/udp/0/quic-v1",
		)
	}
	return addrs
}

// deviceListenAddrs returns explicit listen addresses for the local IPv4 and
// IPv6 interfaces. The wildcard listeners already bind every interface, but
// libp2p reports only loopback for them on Android; an explicit address is
// advertised as is, so peers can find the node over the LAN or public IPv6.
func deviceListenAddrs(ctx context.Context) []string {
	ips := deviceIPs(ctx, ipv4Probes)
	ips = append(ips, deviceIPs(ctx, ipv6Probes)...)
	return listenAddrsForIPs(ips)
}
