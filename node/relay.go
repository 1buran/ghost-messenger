package node

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p/core/event"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"
)

const (
	maxRelayAddrs           = 16
	relayReservationTimeout = 20 * time.Second
)

// ParseRelay parses a relay multiaddr that includes an IP or domain address
// and the relay peer ID. An empty string disables the static relay and returns
// the zero AddrInfo.
func ParseRelay(raw string) (peer.AddrInfo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return peer.AddrInfo{}, nil
	}
	info, err := peer.AddrInfoFromString(raw)
	if err != nil {
		return peer.AddrInfo{}, fmt.Errorf("failed to parse relay address: %w", err)
	}
	if info.ID == "" || len(info.Addrs) == 0 {
		return peer.AddrInfo{}, errors.New("failed to parse relay address: peer id and address are required")
	}
	if !hasRelayHost(info.Addrs) {
		return peer.AddrInfo{}, errors.New("failed to parse relay address: an IP or domain is required")
	}
	return *info, nil
}

// ParseRelays parses relay multiaddrs separated by whitespace (normally one
// per line) and groups their dial addresses by relay peer ID. Stored addresses
// omit the /p2p/<peer-id> suffix.
func ParseRelays(raw string) (map[string][]string, error) {
	lines := strings.Fields(raw)
	if len(lines) == 0 {
		return nil, nil
	}
	if len(lines) > maxRelayAddrs {
		return nil, fmt.Errorf("too many relay addresses: %d (max %d)", len(lines), maxRelayAddrs)
	}

	relays := make(map[string][]string, len(lines))
	for _, line := range lines {
		info, err := ParseRelay(line)
		if err != nil {
			return nil, fmt.Errorf("failed to parse relay %q: %w", line, err)
		}
		id := info.ID.String()
		for _, addr := range info.Addrs {
			rawAddr := addr.String()
			if !slices.Contains(relays[id], rawAddr) {
				relays[id] = append(relays[id], rawAddr)
			}
		}
	}
	return relays, nil
}

// RelayAddrInfos converts the stored relay map into libp2p relay candidates,
// one per relay peer ID with all of its dial addresses.
func RelayAddrInfos(relays map[string][]string) ([]peer.AddrInfo, error) {
	if len(relays) == 0 {
		return nil, nil
	}

	ids := slices.Sorted(maps.Keys(relays))
	infos := make([]peer.AddrInfo, 0, len(ids))
	for _, rawID := range ids {
		id, err := peer.Decode(rawID)
		if err != nil {
			return nil, fmt.Errorf("failed to decode relay peer id %q: %w", rawID, err)
		}
		rawAddrs := relays[rawID]
		if len(rawAddrs) == 0 {
			return nil, fmt.Errorf("relay %q has no addresses", rawID)
		}
		addrs := make([]multiaddr.Multiaddr, 0, len(rawAddrs))
		for _, rawAddr := range rawAddrs {
			addr, err := multiaddr.NewMultiaddr(strings.TrimSpace(rawAddr))
			if err != nil {
				return nil, fmt.Errorf("failed to parse relay address %q: %w", rawAddr, err)
			}
			addrs = append(addrs, addr)
		}
		if !hasRelayHost(addrs) {
			return nil, fmt.Errorf("failed to parse relay %q: an IP or domain is required", rawID)
		}
		infos = append(infos, peer.AddrInfo{ID: id, Addrs: addrs})
	}
	return infos, nil
}

func hasRelayHost(addrs []multiaddr.Multiaddr) bool {
	for _, addr := range addrs {
		for _, proto := range []int{
			multiaddr.P_IP4,
			multiaddr.P_IP6,
			multiaddr.P_DNS,
			multiaddr.P_DNS4,
			multiaddr.P_DNS6,
			multiaddr.P_DNSADDR,
		} {
			if _, err := addr.ValueForProtocol(proto); err == nil {
				return true
			}
		}
	}
	return false
}

// WatchStaticRelay logs static relay reservation state reported by AutoRelay
// until ctx is done. AutoRelay performs the reservation asynchronously and
// emits EvtAutoRelayAddrsUpdated when its circuit addresses change.
func WatchStaticRelay(ctx context.Context, h host.Host) {
	sub, err := h.EventBus().Subscribe(new(event.EvtAutoRelayAddrsUpdated))
	if err != nil {
		logger.Warn("failed to subscribe to relay reservation events", "error", err)
		return
	}
	go func() {
		defer func() { _ = sub.Close() }()
		reserved := false
		timer := time.NewTimer(relayReservationTimeout)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if !reserved {
					logger.Warn("Static relay reservation not established",
						"timeout", relayReservationTimeout,
						"hint", "check relay reachability and allowlist")
				}
			case raw, ok := <-sub.Out():
				if !ok {
					return
				}
				evt, ok := raw.(event.EvtAutoRelayAddrsUpdated)
				if !ok {
					continue
				}
				switch {
				case len(evt.RelayAddrs) > 0 && !reserved:
					reserved = true
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					logger.Success("Static relay reservation acquired",
						"addresses", evt.RelayAddrs)
				case len(evt.RelayAddrs) == 0 && reserved:
					reserved = false
					logger.Warn("Static relay reservation lost")
					timer.Reset(relayReservationTimeout)
				}
			}
		}
	}()
}
