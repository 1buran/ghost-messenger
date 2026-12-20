package node

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"

	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/discovery"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
	"github.com/libp2p/go-libp2p/p2p/discovery/util"
	"github.com/multiformats/go-multiaddr"
	manet "github.com/multiformats/go-multiaddr/net"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const GlobalRoom = "ghost-messenger-global-room"

const (
	scanInterval     = time.Minute
	maxRetryInterval = 15 * time.Minute
)

type retryState struct {
	attempts int
	next     time.Time
}

type Repository interface {
	LoadRooms() ([]string, error)
	AliasPeer(id types.PeerID) string
	ContactExists(id types.PeerID) bool
	AccountNode(id types.PeerID) bool
}

// ScanResult is one discovery pass: dial targets and nearby peers for the
// NEARBY list. Dial targets include saved contacts and account nodes.
type ScanResult struct {
	Peers  []peer.AddrInfo
	Nearby []types.PeerID
}

// Discovery is the node's DHT scanner and contact dialer.
type Discovery struct {
	host    host.Host
	routing *routing.RoutingDiscovery
	dht     *dht.IpfsDHT
	repo    Repository
	notify  func([]types.PeerID)

	lastNearby []types.PeerID
	hasScanned bool
	retries    map[peer.ID]retryState
}

// NewDiscoveryService returns a service that announces the node rooms, dials
// the saved contacts found in the global room and reports nearby peers for
// NEARBY without connecting to them. notify runs in the scan loop and must not
// block.
func NewDiscoveryService(h host.Host, repo Repository, notify func([]types.PeerID)) (*Discovery, error) {
	switch {
	case h == nil:
		return nil, errors.New("host is nil")
	case repo == nil:
		return nil, errors.New("repo is nil")
	case notify == nil:
		return nil, errors.New("notify is nil")
	}
	return &Discovery{
		host:    h,
		repo:    repo,
		notify:  notify,
		retries: make(map[peer.ID]retryState),
	}, nil
}

func (d *Discovery) Start(ctx context.Context) {
	kademlia, rt := Announce(ctx, d.host)
	if kademlia == nil || rt == nil {
		logger.Fail("DHT is unavailable, discovery is disabled")
		return
	}
	d.dht = kademlia
	d.routing = rt
	go d.keepAnnouncing(ctx)
	go d.keepScanning(ctx)
}

func (d *Discovery) keepAnnouncing(ctx context.Context) {
	// util.Advertise is persistent: it re-advertises each room at 7/8 of
	// the returned TTL until ctx is done.
	rooms, err := d.repo.LoadRooms()
	if err != nil {
		logger.Fail("announcing failed", "error", err)
	} else {
		logger.WithPrefix("⚞").Info("Announcing", "rooms", rooms)
		for _, room := range rooms {
			util.Advertise(ctx, d.routing, room)
		}
	}
}

// Scan finds the peers in the global room and splits them into saved contacts
// and nearby peers for NEARBY. It does not dial: the caller owns the result.
func (d *Discovery) Scan(ctx context.Context) (ScanResult, error) {
	if d.routing == nil {
		return ScanResult{}, errors.New("discovery is not ready")
	}

	networks := DeviceNetworks(ctx)
	networks6 := DeviceNetworksIPv6(ctx)
	peers, err := d.routing.FindPeers(ctx, GlobalRoom, discovery.Limit(100))
	if err != nil {
		return ScanResult{}, fmt.Errorf("failed to find peers: %w", err)
	}

	result := ScanResult{Nearby: make([]types.PeerID, 0)}
	seen := make(map[types.PeerID]bool)

	for p := range peers {
		if p.ID == d.host.ID() {
			continue
		}

		p.Addrs = multiaddr.FilterAddrs(p.Addrs,
			isNotLoopback,
			isNotUnreachable(networks),
			isNotUnreachableIPv6(networks6))

		node := types.PeerID(p.ID.String())
		if seen[node] {
			continue
		}
		seen[node] = true

		if d.repo.ContactExists(node) || d.repo.AccountNode(node) {
			result.Peers = append(result.Peers, p)
			continue
		}

		if len(p.Addrs) == 0 {
			continue
		}
		result.Nearby = append(result.Nearby, node)
	}

	slices.Sort(result.Nearby)
	return result, nil
}

func (d *Discovery) keepScanning(ctx context.Context) {
	ticker := time.NewTicker(scanInterval)
	defer ticker.Stop()

	for {
		d.scanNetwork(ctx)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (d *Discovery) scanNetwork(ctx context.Context) {
	result, err := d.Scan(ctx)
	if err != nil {
		logger.Fail("find peers failed", "error", err)
		return
	}

	// Report NEARBY only when the sorted set changed, then dial the peers.
	if !d.hasScanned || !slices.Equal(d.lastNearby, result.Nearby) {
		d.hasScanned = true
		d.lastNearby = slices.Clone(result.Nearby)
		d.notify(result.Nearby)
	}
	d.ConnectPeers(ctx, result.Peers)
}

// retryDelay returns the pause after a failed scan dial: 2m, 4m, 8m, then
// capped at 15m.
func retryDelay(attempts int) time.Duration {
	return min(2*scanInterval<<min(attempts-1, 3), maxRetryInterval)
}

// ConnectPeers dials saved contacts and account nodes sequentially. The libp2p
// host owns the parallel dialing inside one peer. A peer whose last dial failed
// is skipped until its retry backoff expires.
func (d *Discovery) ConnectPeers(ctx context.Context, peers []peer.AddrInfo) {
	for _, p := range peers {
		if d.host.Network().Connectedness(p.ID) == network.Connected {
			delete(d.retries, p.ID)
			continue
		}
		if state, ok := d.retries[p.ID]; ok && time.Now().Before(state.next) {
			continue
		}

		node := types.PeerID(p.ID.String())
		alias := d.repo.AliasPeer(node)
		if alias == "" {
			alias = string(node)
		}
		addrs := d.dialAddrs(ctx, p.ID, p.Addrs)
		if len(addrs) == 0 {
			logger.WithPrefix("◯").Info(alias, "status", "offline")
			continue
		}

		connectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := d.dial(connectCtx, p.ID, addrs)
		cancel()
		if err != nil {
			state := d.retries[p.ID]
			state.attempts++
			state.next = time.Now().Add(retryDelay(state.attempts))
			d.retries[p.ID] = state
			logger.Fail("Connect to", alias, addrs, "error", err)
			continue
		}
		delete(d.retries, p.ID)
		logger.Success("Connect to", alias, addrs)
	}
}

func (d *Discovery) ConnectedPeers() (peers, bots []types.PeerID) { // todo: change it to normal search
	for _, peer := range d.host.Network().Peers() {
		protocols, err := d.host.Peerstore().GetProtocols(peer)
		if err != nil {
			logger.Fail("failed to get peer protocols", "error", err)
		}
		for _, proto := range protocols {
			if proto == protocol.ChatStreamID {
				peers = append(peers, types.PeerID(peer.String()))
			}
			if protocol.IsBotProtocol(string(proto)) {
				bots = append(bots, types.PeerID(peer.String()))
			}
		}
	}
	return
}

// SupportsBot reports whether the peerstore knows the node serves the typed
// bot protocol. It only reads the local peerstore and never dials the node:
// Identify fills the protocols once the node connects.
func (d *Discovery) SupportsBot(node types.PeerID) bool {
	peerID, err := node.Decode()
	if err != nil {
		return false
	}
	protocols, err := d.host.Peerstore().GetProtocols(peerID)
	if err != nil {
		return false
	}
	for _, proto := range protocols {
		if protocol.IsBotProtocol(string(proto)) {
			return true
		}
	}
	return false
}

// Connected reports whether the peer has a live connection.
func (d *Discovery) Connected(id types.PeerID) bool {
	peerID, err := id.Decode()
	return err == nil && d.host.Network().Connectedness(peerID) == network.Connected
}

// Connect dials the peer using known peerstore addresses before falling back to
// DHT peer routing. It is the on-demand path for a MEET to a peer outside
// contacts: no address is stored in the contact repository for such a peer.
func (d *Discovery) Connect(ctx context.Context, node types.PeerID) error {
	pid, err := node.Decode()
	if err != nil {
		return fmt.Errorf("failed to decode peer id: %w", err)
	}
	if d.host.Network().Connectedness(pid) == network.Connected {
		return nil
	}

	var dialErr error
	if addrs := filterDialAddrs(ctx, d.host.Peerstore().Addrs(pid)); len(addrs) > 0 {
		dialErr = d.dial(ctx, pid, addrs)
		if dialErr == nil {
			return nil
		}
	}

	if d.dht == nil {
		if dialErr != nil {
			return fmt.Errorf("failed to connect to peer: %w", dialErr)
		}
		return errors.New("dht is not ready")
	}
	info, err := d.dht.FindPeer(ctx, pid)
	if err != nil {
		if dialErr != nil {
			return fmt.Errorf("failed to connect to peer: %w", dialErr)
		}
		return fmt.Errorf("failed to find peer: %w", err)
	}
	info.Addrs = filterDialAddrs(ctx, info.Addrs)
	if len(info.Addrs) == 0 {
		if dialErr != nil {
			return fmt.Errorf("failed to connect to peer: %w", dialErr)
		}
		return errors.New("failed to connect to peer: no reachable addresses")
	}
	if err := d.dial(ctx, pid, info.Addrs); err != nil {
		return fmt.Errorf("failed to connect to peer: %w", err)
	}
	return nil
}

// dial connects to pid using addrs and known direct addresses. BasicHost.Connect
// dials every address known in the peerstore for the peer, including stale
// addresses from DHT lookups and previous sessions, so replace the peerstore set
// before dialling.
func (d *Discovery) dial(ctx context.Context, pid peer.ID, addrs []multiaddr.Multiaddr) error {
	if len(addrs) == 0 {
		return errors.New("no dial addresses")
	}
	merged := d.dialAddrs(ctx, pid, addrs)
	ps := d.host.Peerstore()
	ps.ClearAddrs(pid)
	ps.AddAddrs(pid, merged, peerstore.TempAddrTTL)
	return d.host.Connect(ctx, peer.AddrInfo{ID: pid, Addrs: merged})
}

// dialAddrs filters the scan addrs and appends direct addresses already known
// for pid (for example from Identify). Public DHT servers strip private
// addresses from provider records, so without this a peer that also advertises
// a relay address is dialled only through the relay even on the same LAN.
func (d *Discovery) dialAddrs(
	ctx context.Context,
	pid peer.ID,
	addrs []multiaddr.Multiaddr,
) []multiaddr.Multiaddr {
	merged := slices.Clone(filterDialAddrs(ctx, addrs))
	known := multiaddr.FilterAddrs(d.host.Peerstore().Addrs(pid), isDirectDialAddr)
	for _, addr := range filterDialAddrs(ctx, known) {
		if !slices.ContainsFunc(merged, addr.Equal) {
			merged = append(merged, addr)
		}
	}
	return merged
}

// isDirectDialAddr reports whether addr is a private address usable on the
// local network, excluding loopback and circuit relay addresses.
func isDirectDialAddr(addr multiaddr.Multiaddr) bool {
	if _, err := addr.ValueForProtocol(multiaddr.P_CIRCUIT); err == nil {
		return false
	}
	return manet.IsPrivateAddr(addr) && !manet.IsIPLoopback(addr)
}

// filterDialAddrs drops addresses this host cannot use to dial a peer:
// loopback, unspecified, link-local and private addresses outside the local
// networks. A loopback-only set is kept so two nodes on the same machine still
// connect.
func filterDialAddrs(ctx context.Context, addrs []multiaddr.Multiaddr) []multiaddr.Multiaddr {
	reachable := multiaddr.FilterAddrs(addrs,
		isNotLoopback,
		isNotUnreachable(DeviceNetworks(ctx)),
		isNotUnreachableIPv6(DeviceNetworksIPv6(ctx)))
	if len(reachable) > 0 {
		return reachable
	}
	if len(multiaddr.FilterAddrs(addrs, isNotLoopback)) == 0 {
		return addrs
	}
	return reachable
}

func isNotLoopback(addr multiaddr.Multiaddr) bool {
	return !manet.IsIPLoopback(addr) && !manet.IsIPUnspecified(addr)
}

func isNotUnreachable(networks []*net.IPNet) func(addrs multiaddr.Multiaddr) bool {
	return func(addr multiaddr.Multiaddr) bool {
		var ipStr string
		// todo: parse via addr.ValueForProtocol(multiaddr.P_IP4) instead of
		// fragile strings.Split over the string form.
		parts := strings.Split(addr.String(), "/")
		for i, p := range parts {
			if p == "ip4" && i+1 < len(parts) {
				ipStr = parts[i+1]
				break
			}
		}

		if ipStr == "" {
			// IPv6 address, we do not filter them at all,
			// in 99% cases this is public (internet) address.
			// Also it may special p2p addresses.
			return true
		}

		ip := net.ParseIP(ipStr)
		if ip == nil {
			return false // bad(malformed) address
		}

		if ip.IsPrivate() {
			for _, nw := range networks {
				if nw.Contains(ip) {
					return true
				}
			}
			return false
		}

		return true // internet(public) ip address
	}
}

func isNotUnreachableIPv6(networks []*net.IPNet) func(multiaddr.Multiaddr) bool {
	return func(addr multiaddr.Multiaddr) bool {
		var ipStr string
		parts := strings.Split(addr.String(), "/")
		for i, p := range parts {
			if p == "ip6" && i+1 < len(parts) {
				ipStr = parts[i+1]
				break
			}
		}

		if ipStr == "" {
			return true // not IPv6, skip it
		}

		ip := net.ParseIP(ipStr)
		if ip == nil {
			return false
		}

		// Filter out Link-Local (fe80::) cos they are not routed
		if ip.IsLinkLocalUnicast() {
			return false
		}

		// Unique Local Addresses (ULA)
		if ip.IsPrivate() {
			for _, nw := range networks {
				if nw.Contains(ip) {
					return true
				}
			}
			return false
		}

		return true // internet(global) IPv6 address
	}
}
