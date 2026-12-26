package contactsync

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// nodesAckedPrefix stores the last acknowledged nodes version per peer.
	nodesAckedPrefix = "sync:nodes:"
)

// HandleNodes reads one master-owned nodes frame.
func (s *Syncer) HandleNodes(stream network.Stream) {
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(contactsSyncTimeout))
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()

	remote := types.PeerID(stream.Conn().RemotePeer().String())
	frame, err := protocol.ReadSyncNodes(stream)
	if err != nil {
		logger.Warn("sync nodes incoming frame failed", "from", remote, "error", err)
		return
	}

	switch frame.GetType() {
	case protocol.GhostNodesSync_PUSH:
		s.handleNodesPush(ctx, remote, frame)
	case protocol.GhostNodesSync_ACK:
		s.handleNodesAck(remote, frame)
	case protocol.GhostNodesSync_ERROR:
		logger.Warn("sync nodes outgoing update failed", "to", remote, "error", frame.GetError())
	default:
		logger.Warn("sync nodes incoming frame unsupported", "from", remote, "type", frame.GetType())
	}
}

func (s *Syncer) handleNodesPush(ctx context.Context, remote types.PeerID, frame *protocol.GhostNodesSync) {
	local, err := s.localEntry()
	if err != nil {
		return
	}
	masterID, err := identity.DevicePeerID(local.AccountPub)
	if err != nil || remote != masterID {
		return
	}
	if err := verifyNodesFrame(frame, local.AccountPub); err != nil {
		logger.Warn("sync nodes incoming update failed", "from", remote, "error", err)
		return
	}
	nodes := frame.GetNodes()
	if nodes == nil {
		return
	}
	if err := verifyNodes(nodes, local.AccountPub); err != nil {
		logger.Warn("sync nodes incoming update failed", "from", remote, "error", err)
		return
	}
	accepted, err := s.nodes.Apply(nodes.GetVersion(), nodes.GetNodes())
	if err != nil {
		logger.Warn("sync nodes incoming update failed", "from", remote, "error", err)
		return
	}
	if accepted {
		if err := s.saveNodeCerts(nodes.GetNodes()); err != nil {
			logger.Warn("sync nodes incoming update failed", "from", remote, "error", err)
			return
		}
		if err := s.pruneAccountCerts(local.AccountID, nodes.GetNodes()); err != nil {
			logger.Warn("sync nodes prune failed", "from", remote, "error", err)
		}
	}
	if err := s.sendNodesAck(ctx, remote, nodes.GetVersion()); err != nil {
		logger.Warn("sync nodes outgoing ack failed", "to", remote, "error", err)
		return
	}
	if accepted {
		logger.Success("sync nodes incoming update", "from", remote,
			"version", nodes.GetVersion(), "nodes", len(nodes.GetNodes()))
	}
}

func (s *Syncer) handleNodesAck(remote types.PeerID, frame *protocol.GhostNodesSync) {
	local, remoteEntry, err := s.authorize(remote)
	if err != nil {
		return
	}
	if err := verifyNodesFrame(frame, remoteEntry.DevicePub); err != nil {
		return
	}
	if s.masterKey(local.AccountID) == nil || frame.GetAckedVersion() == 0 {
		return
	}
	key := nodesAckedKey(local.AccountID, remote)
	err = s.runtime.UpdateRuntime(key, func(current []byte, found bool) ([]byte, bool, error) {
		if found && len(current) == 8 && binaryVersion(current) >= frame.GetAckedVersion() {
			return nil, false, nil
		}
		value := make([]byte, 8)
		binary.BigEndian.PutUint64(value, frame.GetAckedVersion())
		return value, true, nil
	})
	if err != nil {
		logger.Warn("sync nodes incoming ack failed", "from", remote, "error", err)
	}
}

// RemoveNode removes a device from the account. Only the account master can
// call it. The node disappears from the nodes and its certificate is
// deleted; contact sync from that device is rejected afterwards.
func (s *Syncer) RemoveNode(peer types.PeerID) error {
	local, err := s.localEntry()
	if err != nil {
		return err
	}
	if s.masterKey(local.AccountID) == nil {
		return errors.New("only the account master can remove a node")
	}
	if peer == s.local {
		return errors.New("cannot remove the master node")
	}
	if err := s.devices.Delete(peer); err != nil {
		return fmt.Errorf("failed to delete the device certificate: %w", err)
	}
	return s.RefreshNodes()
}

// RefreshNodes rebuilds and persists the master nodes and starts a best-effort
// push to connected devices. Offline devices receive the pending nodes version
// when they connect. Only the account master calls it.
func (s *Syncer) RefreshNodes() error {
	local, err := s.localEntry()
	if err != nil {
		return err
	}
	accountKey := s.masterKey(local.AccountID)
	if accountKey == nil {
		return nil
	}
	nodes, err := s.buildNodes(local)
	if err != nil {
		return err
	}
	if _, err := s.nodes.Save(nodes); err != nil {
		return err
	}
	if err := s.pruneAccountCerts(local.AccountID, nodes); err != nil {
		logger.Warn("sync nodes prune failed", "error", err)
	}
	// Best-effort push; offline devices get the pending version on connect.
	go s.gossipNodes()
	return nil
}

func (s *Syncer) pruneAccountCerts(accountID types.GhostID, nodes []*protocol.GhostNode) error {
	active := make(map[types.PeerID]struct{}, len(nodes))
	for _, node := range nodes {
		if node != nil {
			active[types.PeerID(node.GetPeerId())] = struct{}{}
		}
	}
	stale := make([]types.PeerID, 0)
	err := s.devices.Each(func(id types.PeerID, cert *protocol.GhostDeviceCert) bool {
		entry, err := identity.VerifyCert(cert)
		if err != nil || entry.AccountID != accountID || id == s.local {
			return true
		}
		if _, ok := active[id]; !ok {
			stale = append(stale, id)
		}
		return true
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range stale {
		if err := s.devices.Delete(id); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Syncer) saveNodeCerts(nodes []*protocol.GhostNode) error {
	for _, node := range nodes {
		if node == nil || node.GetCert() == nil {
			continue
		}
		if err := s.devices.Save(types.PeerID(node.GetPeerId()), node.GetCert()); err != nil {
			return fmt.Errorf("failed to save nodes device certificate: %w", err)
		}
	}
	return nil
}

func (s *Syncer) masterNodes(local identity.Entry) (*protocol.GhostNodes, error) {
	nodes, err := s.buildNodes(local)
	if err != nil {
		return nil, err
	}
	// masterNodes is called only after the master-key check.
	version, err := s.nodes.Save(nodes)
	if err != nil {
		return nil, err
	}
	return &protocol.GhostNodes{Version: version, Nodes: nodes}, nil
}

func (s *Syncer) buildNodes(local identity.Entry) ([]*protocol.GhostNode, error) {
	nodes := make([]*protocol.GhostNode, 0)
	err := s.devices.Each(func(id types.PeerID, cert *protocol.GhostDeviceCert) bool {
		entry, err := identity.VerifyCert(cert)
		if err != nil || entry.AccountID != local.AccountID {
			return true
		}
		if !entry.Matches(local.AccountID, local.AccountPub) {
			return true
		}
		nodes = append(nodes, &protocol.GhostNode{PeerId: string(id), Cert: cert})
		return true
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load account devices: %w", err)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].GetPeerId() < nodes[j].GetPeerId() })
	return nodes, nil
}

// gossipNodes pushes the current nodes version to every connected account
// device.
func (s *Syncer) gossipNodes() {
	local, err := s.localEntry()
	if err != nil {
		return
	}
	if s.masterKey(local.AccountID) == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()
	for _, peer := range s.host.Network().Peers() {
		node := types.PeerID(peer.String())
		if node != s.local && s.activeNode(local, node) {
			_ = s.sendNodesIfNeeded(ctx, local.AccountID, node)
		}
	}
}

func nodesAckedKey(accountID types.GhostID, peer types.PeerID) string {
	return nodesAckedPrefix + string(accountID) + ":" + string(peer)
}

func binaryVersion(data []byte) uint64 {
	return binary.BigEndian.Uint64(data)
}
