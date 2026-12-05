package state

import (
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/protocol"
)

// NodeStore is the node-list storage needed by the node registry.
type NodeStore interface {
	LoadNodes() (uint64, []*protocol.GhostNode, error)
	UpdateNodes(
		fn func(version uint64, nodes []*protocol.GhostNode) (
			nextVersion uint64,
			nextNodes []*protocol.GhostNode,
			write bool,
			err error,
		),
	) error
}

// Nodes stores and versions the master-owned account nodes.
type Nodes struct {
	store NodeStore
}

// NewNodes returns a node-list registry backed by store.
func NewNodes(store NodeStore) *Nodes {
	return &Nodes{store: store}
}

// Load returns the stored nodes version and list.
func (n *Nodes) Load() (uint64, []*protocol.GhostNode, error) {
	return n.store.LoadNodes()
}

// Save stores the master-owned nodes with a monotonic version. Only the
// account master calls it. It keeps the existing version when the node list
// did not change.
func (n *Nodes) Save(nodes []*protocol.GhostNode) (uint64, error) {
	var version uint64
	err := n.store.UpdateNodes(func(
		current uint64,
		stored []*protocol.GhostNode,
	) (uint64, []*protocol.GhostNode, bool, error) {
		if current != 0 && sameNodes(stored, nodes) {
			version = current
			return 0, nil, false, nil
		}
		version = nextNodeVersion(current)
		return version, nodes, true, nil
	})
	return version, err
}

// Apply stores nodes when version is newer than the local list. It reports
// whether the incoming list is at least as new as the local one.
func (n *Nodes) Apply(version uint64, nodes []*protocol.GhostNode) (bool, error) {
	accepted := false
	err := n.store.UpdateNodes(func(
		current uint64,
		_ []*protocol.GhostNode,
	) (uint64, []*protocol.GhostNode, bool, error) {
		accepted = version >= current
		if version > current {
			return version, nodes, true, nil
		}
		return 0, nil, false, nil
	})
	return accepted, err
}

func nextNodeVersion(current uint64) uint64 {
	next := uint64(time.Now().UnixNano())
	if next <= current {
		return current + 1
	}
	return next
}

func sameNodes(a, b []*protocol.GhostNode) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].GetPeerId() != b[i].GetPeerId() {
			return false
		}
		if !proto.Equal(a[i].GetCert(), b[i].GetCert()) {
			return false
		}
	}
	return true
}
