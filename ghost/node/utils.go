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

func DeviceNetworks(ctx context.Context) []*net.IPNet {
	probes := []string{
		"8.8.8.8:80",         // Internet
		"10.255.255.255:80",  // Class A
		"172.31.255.255:80",  // Class B
		"192.168.255.255:80", // Class C
	}

	var networks []*net.IPNet
	seen := make(map[string]bool)
	var d net.Dialer
	for _, host := range probes {
		conn, err := d.DialContext(ctx, "udp", host)
		if err != nil {
			continue // network is unreachable, skip it
		}
		localAddr := conn.LocalAddr().(*net.UDPAddr)
		_ = conn.Close()

		ip := localAddr.IP
		if ip == nil || ip.IsLoopback() || ip.Equal(net.IPv4zero) {
			continue
		}

		if seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true

		mask := ip.DefaultMask()
		networks = append(networks, &net.IPNet{
			IP:   ip.Mask(mask), // convert IP address to Network address
			Mask: mask,
		})
	}
	return networks
}

func DeviceNetworksIPv6(ctx context.Context) []*net.IPNet {
	probes := []string{
		"[2001:4860:4860::8888]:80", // Internet (global)
		"[ff02::1]:80",              // All Nodes Multicast (local)
	}

	var networks []*net.IPNet
	var d net.Dialer
	for _, host := range probes {
		conn, err := d.DialContext(ctx, "udp", host)
		if err != nil {
			continue
		}
		localAddr := conn.LocalAddr().(*net.UDPAddr)
		_ = conn.Close()

		ip := localAddr.IP
		if ip == nil || ip.IsLoopback() {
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
