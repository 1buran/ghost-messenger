package nodes

import (
	"testing"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/protocol"
)

func newTestDB(t *testing.T) *badger.DB {
	t.Helper()
	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestSaveAndLoadNodes(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	first := []*protocol.GhostNode{
		{PeerId: "peer-2", Cert: &protocol.GhostDeviceCert{}},
		{PeerId: "peer-1", Cert: &protocol.GhostDeviceCert{}},
	}
	if err := repo.SaveNodes(7, first); err != nil {
		t.Fatal("❌", err)
	}
	version, nodes, err := repo.LoadNodes()
	if err != nil {
		t.Fatal("❌", err)
	}
	if version != 7 || len(nodes) != 2 {
		t.Fatalf("❌ nodes = (%d, %d nodes), want (7, 2)", version, len(nodes))
	}

	second := []*protocol.GhostNode{{PeerId: "peer-3", Cert: &protocol.GhostDeviceCert{}}}
	if err := repo.SaveNodes(8, second); err != nil {
		t.Fatal("❌", err)
	}
	version, nodes, err = repo.LoadNodes()
	if err != nil {
		t.Fatal("❌", err)
	}
	if version != 8 || len(nodes) != 1 || nodes[0].GetPeerId() != "peer-3" {
		t.Fatalf("❌ replaced nodes = (%d, %+v), want version 8 and peer-3", version, nodes)
	}
}

func TestUpdateNodes(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	first := []*protocol.GhostNode{{PeerId: "peer-1", Cert: &protocol.GhostDeviceCert{}}}
	if err := repo.SaveNodes(7, first); err != nil {
		t.Fatal("❌", err)
	}

	second := []*protocol.GhostNode{{PeerId: "peer-2", Cert: &protocol.GhostDeviceCert{}}}
	err := repo.UpdateNodes(func(version uint64, nodes []*protocol.GhostNode) (
		uint64, []*protocol.GhostNode, bool, error,
	) {
		if version != 7 || len(nodes) != 1 || nodes[0].GetPeerId() != "peer-1" {
			t.Fatalf("❌ UpdateNodes current = (%d, %+v), want version 7 and peer-1", version, nodes)
		}
		return 8, second, true, nil
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	version, nodes, err := repo.LoadNodes()
	if err != nil || version != 8 || len(nodes) != 1 || nodes[0].GetPeerId() != "peer-2" {
		t.Fatalf("❌ updated nodes = (%d, %+v, %v), want version 8 and peer-2", version, nodes, err)
	}

	err = repo.UpdateNodes(func(uint64, []*protocol.GhostNode) (
		uint64, []*protocol.GhostNode, bool, error,
	) {
		return 9, nil, false, nil
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	version, _, err = repo.LoadNodes()
	if err != nil || version != 8 {
		t.Fatalf("❌ skipped UpdateNodes version = (%d, %v), want 8", version, err)
	}
}

func TestSaveNodesRejectsDuplicates(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	nodes := []*protocol.GhostNode{
		{PeerId: "peer-1", Cert: &protocol.GhostDeviceCert{}},
		{PeerId: "peer-1", Cert: &protocol.GhostDeviceCert{}},
	}
	if err := repo.SaveNodes(1, nodes); err == nil {
		t.Fatal("❌ SaveNodes accepted duplicate nodes")
	}
}
