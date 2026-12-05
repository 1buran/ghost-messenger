// Package nodes stores the master-owned account node list under the nodes:
// prefix. Presence is runtime-only and is not persisted here.
package nodes

import (
	"encoding/binary"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

const (
	versionKey = "nodes:version"
	itemPrefix = "nodes:item:"
)

// Repo stores the current account nodes and their version.
type Repo struct {
	db *badger.DB
}

// New returns an account-node repository backed by db.
func New(db *badger.DB) *Repo {
	return &Repo{db: db}
}

// LoadNodes returns the stored node-list version and nodes. A missing node list
// is reported as version zero and an empty list.
func (r Repo) LoadNodes() (uint64, []*protocol.GhostNode, error) {
	var version uint64
	var items []*protocol.GhostNode
	err := r.db.View(func(txn *badger.Txn) error {
		var err error
		version, items, err = loadNodesTxn(txn)
		return err
	})
	if err != nil {
		return 0, nil, fmt.Errorf("failed to load nodes: %w", err)
	}
	return version, items, nil
}

// Version returns the stored nodes version.
func (r Repo) Version() (uint64, error) {
	data, err := dbutil.Load(r.db, versionKey)
	if errors.Is(err, badger.ErrKeyNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if len(data) != 8 {
		return 0, errors.New("stored nodes version is invalid")
	}
	return binary.BigEndian.Uint64(data), nil
}

// SaveNodes replaces the stored account nodes in one transaction.
func (r Repo) SaveNodes(version uint64, nodes []*protocol.GhostNode) error {
	if err := validateNodes(version, nodes); err != nil {
		return err
	}
	return r.db.Update(func(txn *badger.Txn) error {
		return saveNodesTxn(txn, version, nodes)
	})
}

// UpdateNodes atomically loads the current nodes, calls fn and saves the
// returned list when write is true. fn runs inside the write transaction and
// must not call this repository again.
func (r Repo) UpdateNodes(
	fn func(version uint64, nodes []*protocol.GhostNode) (
		nextVersion uint64,
		nextNodes []*protocol.GhostNode,
		write bool,
		err error,
	),
) error {
	return r.db.Update(func(txn *badger.Txn) error {
		version, nodes, err := loadNodesTxn(txn)
		if err != nil {
			return err
		}
		nextVersion, nextNodes, write, err := fn(version, nodes)
		if err != nil || !write {
			return err
		}
		if err := validateNodes(nextVersion, nextNodes); err != nil {
			return err
		}
		return saveNodesTxn(txn, nextVersion, nextNodes)
	})
}

func loadNodesTxn(txn *badger.Txn) (uint64, []*protocol.GhostNode, error) {
	var version uint64
	items := make([]*protocol.GhostNode, 0)

	item, err := txn.Get([]byte(versionKey))
	if err == nil {
		data, err := item.ValueCopy(nil)
		if err != nil {
			return 0, nil, err
		}
		if len(data) == 8 {
			version = binary.BigEndian.Uint64(data)
		}
	} else if !errors.Is(err, badger.ErrKeyNotFound) {
		return 0, nil, err
	}

	prefix := []byte(itemPrefix)
	it := txn.NewIterator(badger.DefaultIteratorOptions)
	defer it.Close()
	for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
		data, err := it.Item().ValueCopy(nil)
		if err != nil {
			return 0, nil, err
		}
		node := new(protocol.GhostNode)
		if err := proto.Unmarshal(data, node); err != nil {
			return 0, nil, fmt.Errorf("failed to unmarshal node: %w", err)
		}
		items = append(items, node)
	}
	return version, items, nil
}

func validateNodes(version uint64, nodes []*protocol.GhostNode) error {
	if version == 0 {
		return errors.New("nodes version is missing")
	}
	seen := make(map[types.PeerID]struct{}, len(nodes))
	for _, node := range nodes {
		if node == nil || node.GetPeerId() == "" || node.GetCert() == nil {
			return errors.New("account node is incomplete")
		}
		if _, ok := seen[types.PeerID(node.GetPeerId())]; ok {
			return fmt.Errorf("account node %s is duplicated", node.GetPeerId())
		}
		seen[types.PeerID(node.GetPeerId())] = struct{}{}
	}
	return nil
}

func saveNodesTxn(txn *badger.Txn, version uint64, nodes []*protocol.GhostNode) error {
	if err := deletePrefixTxn(txn, []byte(itemPrefix)); err != nil {
		return err
	}
	for _, node := range nodes {
		data, err := proto.MarshalOptions{Deterministic: true}.Marshal(node)
		if err != nil {
			return fmt.Errorf("failed to marshal node: %w", err)
		}
		key := itemPrefix + node.GetPeerId()
		if err := txn.Set([]byte(key), data); err != nil {
			return err
		}
	}
	versionBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(versionBytes, version)
	return txn.Set([]byte(versionKey), versionBytes)
}

func deletePrefixTxn(txn *badger.Txn, prefix []byte) error {
	opts := badger.DefaultIteratorOptions
	opts.PrefetchValues = false
	it := txn.NewIterator(opts)
	defer it.Close()

	keys := make([][]byte, 0)
	for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
		keys = append(keys, it.Item().KeyCopy(nil))
	}
	for _, key := range keys {
		if err := txn.Delete(key); err != nil {
			return err
		}
	}
	return nil
}
