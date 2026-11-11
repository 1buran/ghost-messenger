package presence

import (
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakePeers struct {
	peers []types.PeerID
	bots  []types.PeerID
}

func (f fakePeers) ConnectedPeers() (peers, bots []types.PeerID) {
	return f.peers, f.bots
}

type fakeRoster struct {
	ids   map[types.PeerID]types.GhostID
	saved map[types.GhostID]bool
}

func (f fakeRoster) ID(node types.PeerID) types.GhostID { return f.ids[node] }
func (f fakeRoster) Saved(id types.GhostID) bool        { return f.saved[id] }

func scanMonitor(t *testing.T, m *Monitor) Changes {
	t.Helper()

	eff := m.Update(Refresh{})
	if eff == nil {
		t.Fatal("❌ expected a presence scan effect")
	}
	msg := eff()
	if msg == nil {
		return nil
	}
	eff = m.Update(msg)
	if eff == nil {
		return nil
	}
	msg = eff()
	changes, ok := msg.(Changes)
	if !ok {
		t.Fatalf("❌ scan result = %#v, want presence.Changes", msg)
	}
	return changes
}

func TestMonitorEmitsOnlyChanges(t *testing.T) {
	t.Parallel()

	peers := &fakePeers{peers: []types.PeerID{"peer-1"}}
	roster := fakeRoster{
		ids:   map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved: map[types.GhostID]bool{"ghost-1": true},
	}
	monitor, err := NewMonitor(peers, roster)
	if err != nil {
		t.Fatal("❌", err)
	}

	changes := scanMonitor(t, monitor)
	if len(changes) != 1 || changes[0] != (Change{Peer: "ghost-1", Online: true}) {
		t.Fatalf("❌ changes = %+v, want one online change", changes)
	}

	if changes := scanMonitor(t, monitor); len(changes) != 0 {
		t.Fatalf("❌ unchanged scan emitted %+v", changes)
	}

	peers.peers = nil
	changes = scanMonitor(t, monitor)
	if len(changes) != 1 || changes[0] != (Change{Peer: "ghost-1", Online: false}) {
		t.Fatalf("❌ changes = %+v, want one offline change", changes)
	}
}

func TestMonitorRejectsNilDependencies(t *testing.T) {
	t.Parallel()

	roster := fakeRoster{}
	if _, err := NewMonitor(nil, roster); err == nil {
		t.Fatal("❌ NewMonitor accepted a nil peer source")
	}
	if _, err := NewMonitor(fakePeers{}, nil); err == nil {
		t.Fatal("❌ NewMonitor accepted a nil roster")
	}
}
