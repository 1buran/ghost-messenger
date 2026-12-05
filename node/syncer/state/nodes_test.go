package state

import (
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
)

func TestNodesSave(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	nodes := NewNodes(store)
	first := []*protocol.GhostNode{{PeerId: "node-a"}}

	version, err := nodes.Save(first)
	if err != nil || version == 0 {
		t.Fatalf("❌ Save = (%d, %v), want a stored version", version, err)
	}
	same, err := nodes.Save(first)
	if err != nil || same != version {
		t.Fatalf("❌ unchanged Save = (%d, %v), want %d", same, err, version)
	}
	second := []*protocol.GhostNode{{PeerId: "node-a"}, {PeerId: "node-b"}}
	next, err := nodes.Save(second)
	if err != nil || next <= version {
		t.Fatalf("❌ changed Save = (%d, %v), want > %d", next, err, version)
	}
}

func TestNodesApply(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	registry := NewNodes(store)
	stored := []*protocol.GhostNode{{PeerId: "node-a"}}
	if err := store.SaveNodes(100, stored); err != nil {
		t.Fatal("❌", err)
	}

	if accepted, err := registry.Apply(99, []*protocol.GhostNode{{PeerId: "old"}}); err != nil || accepted {
		t.Fatalf("❌ older Apply = (%v, %v), want rejected", accepted, err)
	}
	if accepted, err := registry.Apply(100, []*protocol.GhostNode{{PeerId: "equal"}}); err != nil || !accepted {
		t.Fatalf("❌ equal Apply = (%v, %v), want accepted", accepted, err)
	}
	version, nodes, err := store.LoadNodes()
	if err != nil || version != 100 || nodes[0].GetPeerId() != "node-a" {
		t.Fatalf("❌ equal Apply changed nodes = (%d, %v, %v)", version, nodes, err)
	}
	if accepted, err := registry.Apply(101, []*protocol.GhostNode{{PeerId: "new"}}); err != nil || !accepted {
		t.Fatalf("❌ newer Apply = (%v, %v), want accepted", accepted, err)
	}
	version, nodes, err = store.LoadNodes()
	if err != nil || version != 101 || nodes[0].GetPeerId() != "new" {
		t.Fatalf("❌ newer Apply nodes = (%d, %v, %v)", version, nodes, err)
	}
}
