package domain

import (
	"fmt"
	"maps"
	"slices"
)

const (
	// MinPort is the first non-privileged TCP/UDP port.
	MinPort = 1024
	// MaxPort is the highest TCP/UDP port number.
	MaxPort = 65535
	// MaxPortCount bounds how many consecutive ports a node may scan.
	MaxPortCount = 1000
	// DefaultPortStart is the first listen port on a fresh node.
	DefaultPortStart = 4000
	// DefaultPortCount is the default size of the listen port range.
	DefaultPortCount = 100
)

// Network holds the node's persisted network preferences.
type Network struct {
	IPv6Enabled bool
	NATPortMap  bool
	PortStart   int
	PortCount   int
	// Relays maps a relay peer ID to its dial addresses without the /p2p suffix.
	Relays map[string][]string
}

// Equal reports whether n and other hold the same network preferences.
func (n Network) Equal(other Network) bool {
	return n.IPv6Enabled == other.IPv6Enabled &&
		n.NATPortMap == other.NATPortMap &&
		n.PortStart == other.PortStart &&
		n.PortCount == other.PortCount &&
		maps.EqualFunc(n.Relays, other.Relays, slices.Equal)
}

// PortEnd returns the last port in the configured range.
func (n Network) PortEnd() int {
	if n.PortCount < 1 {
		return n.PortStart
	}
	return n.PortStart + n.PortCount - 1
}

// RelayLines returns full dial multiaddrs sorted by relay peer ID.
func (n Network) RelayLines() []string {
	ids := slices.Sorted(maps.Keys(n.Relays))
	lines := make([]string, 0, len(ids))
	for _, id := range ids {
		for _, addr := range n.Relays[id] {
			lines = append(lines, addr+"/p2p/"+id)
		}
	}
	return lines
}

// ValidateNetwork checks the listen port bounds.
func ValidateNetwork(n Network) error {
	if n.PortStart < MinPort || n.PortStart > MaxPort {
		return fmt.Errorf("port start must be between %d and %d", MinPort, MaxPort)
	}
	if n.PortCount < 1 || n.PortCount > MaxPortCount {
		return fmt.Errorf("port count must be between 1 and %d", MaxPortCount)
	}
	if n.PortEnd() > MaxPort {
		return fmt.Errorf("port range must not exceed %d", MaxPort)
	}
	return nil
}
