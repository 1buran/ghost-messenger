package presence

import (
	"errors"
	"sort"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/types"
)

// Refresh asks the monitor to scan the connected contacts now.
type Refresh struct{}

// RefreshInterval is the core.Timer label for contact presence.
const RefreshInterval = "presence15s"

// peerSource reports the peers and the bots that are connected right now.
type peerSource interface {
	ConnectedPeers() (peers, bots []types.PeerID)
}

// roster is the contact state the monitor needs.
type roster interface {
	ID(node types.PeerID) types.GhostID
	Saved(id types.GhostID) bool
	Bot(id types.GhostID) bool
	SetBot(id types.GhostID)
}

// Monitor watches connected contacts and publishes the changes. It implements
// core.Model; the UI and the delivery worker react to the signal.
type Monitor struct {
	peers  peerSource
	roster roster
	online map[types.GhostID]bool
}

type scan struct {
	online map[types.GhostID]bool
	marked map[types.GhostID]bool
}

// NewMonitor returns a Monitor or an error when a required dependency is nil.
func NewMonitor(peers peerSource, roster roster) (*Monitor, error) {
	switch {
	case peers == nil:
		return nil, errors.New("peer source is nil")
	case roster == nil:
		return nil, errors.New("roster is nil")
	}
	return &Monitor{
		peers:  peers,
		roster: roster,
		online: make(map[types.GhostID]bool),
	}, nil
}

// Update implements core.Model.
func (m *Monitor) Update(msg core.Msg) core.Effect {
	switch msg := msg.(type) {
	case core.Timer:
		if msg.Label != RefreshInterval {
			return nil
		}
		return m.scan()

	case Refresh:
		return m.scan()

	case scan:
		changes := m.detectChanges(msg.online)
		// A contact that just connected as a bot may already be online: the
		// bot flag still needs a row refresh to reach the roster and the chat.
		seen := make(map[types.GhostID]bool, len(changes))
		for _, change := range changes {
			seen[change.Peer] = true
		}
		for id := range msg.marked {
			if !seen[id] {
				changes = append(changes, Change{Peer: id, Online: msg.online[id]})
			}
		}
		sort.Slice(changes, func(i, j int) bool { return changes[i].Peer < changes[j].Peer })
		m.online = msg.online
		if len(changes) == 0 {
			return nil
		}
		return func() core.Msg {
			return changes
		}
	}
	return nil
}

func (m *Monitor) scan() core.Effect {
	return func() core.Msg {
		peers, bots := m.peers.ConnectedPeers()
		online := make(map[types.GhostID]bool)
		for _, peerID := range append(append([]types.PeerID(nil), peers...), bots...) {
			id := m.roster.ID(peerID)
			if id != "" && m.roster.Saved(id) {
				online[id] = true
			}
		}
		// The bot protocol is advertised by Identify only while the peer is
		// connected. A contact that was added offline is checked again on every
		// scan and marked once the bot shows up; the pending state is the
		// contact itself in storage, so a restart keeps retrying it.
		marked := make(map[types.GhostID]bool)
		for _, peerID := range bots {
			id := m.roster.ID(peerID)
			if id == "" || !m.roster.Saved(id) || m.roster.Bot(id) {
				continue
			}
			m.roster.SetBot(id)
			marked[id] = true
		}
		return scan{online: online, marked: marked}
	}
}

func (m *Monitor) detectChanges(next map[types.GhostID]bool) Changes {
	changes := make(Changes, 0)
	for id, online := range next {
		if !m.online[id] {
			changes = append(changes, Change{Peer: id, Online: online})
		}
	}
	for id := range m.online {
		if !next[id] {
			changes = append(changes, Change{Peer: id, Online: false})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Peer < changes[j].Peer })
	return changes
}
