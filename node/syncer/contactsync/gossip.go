package contactsync

import (
	"context"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// maxGossipStates bounds one contact PUSH frame.
	maxGossipStates = 64
)

// handleConnected catches a newly connected account device up with pending
// contact changes and, on the master, with the current nodes version.
func (s *Syncer) handleConnected(conn network.Conn) {
	peer := types.PeerID(conn.RemotePeer().String())
	local, err := s.localEntry()
	if err != nil || !s.activeNode(local, peer) {
		return
	}
	if s.notify != nil {
		s.notify.Devices()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
		defer cancel()
		s.gossipContactChangesTo(ctx, local.AccountID, peer)
	}()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
		defer cancel()
		if err := s.requestCerts(ctx, peer); err != nil {
			certsLogger.Warn("sync certs incoming request failed", "from", peer, "error", err)
		}
	}()
	if s.masterKey(local.AccountID) != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
			defer cancel()
			_ = s.sendNodesIfNeeded(ctx, local.AccountID, peer)
		}()
	}
}

// handleDisconnected refreshes the account-device list when a node goes away.
func (s *Syncer) handleDisconnected(conn network.Conn) {
	peer := types.PeerID(conn.RemotePeer().String())
	local, err := s.localEntry()
	if err != nil || !s.activeNode(local, peer) {
		return
	}
	if s.notify != nil {
		s.notify.Devices()
	}
}

// gossipContactChanges pushes pending contact changes to every connected
// account device.
func (s *Syncer) gossipContactChanges() {
	if !s.Synced() {
		return
	}
	local, err := s.localEntry()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()
	for _, peer := range s.host.Network().Peers() {
		node := types.PeerID(peer.String())
		if node == s.local {
			continue
		}
		if !s.activeNode(local, node) {
			continue
		}
		s.gossipContactChangesTo(ctx, local.AccountID, node)
	}
}

// gossipContactChangesTo pushes pending contact changes to one account device.
func (s *Syncer) gossipContactChangesTo(ctx context.Context, accountID types.GhostID, peer types.PeerID) {
	states, err := s.roster.States()
	if err != nil {
		logger.Warn("sync contacts outgoing push failed", "to", peer, "error", err)
		return
	}
	acked, err := s.acks.Load(accountID, peer)
	if err != nil {
		logger.Warn("sync contacts outgoing push failed", "to", peer, "error", err)
		return
	}

	pending := make([]*protocol.GhostContact, 0)
	pushed := 0

	flush := func() {
		if len(pending) == 0 {
			return
		}
		count := len(pending)
		if err := s.sendPush(ctx, peer, pending); err != nil {
			logger.Warn("sync contacts outgoing push failed", "to", peer, "error", err)
		} else {
			pushed += count
		}
		pending = pending[:0]
	}

	for _, state := range states {
		if state.UpdatedAt <= acked[state.Record.ID] {
			continue
		}
		pending = append(pending, contactToProto(state))
		if len(pending) >= maxGossipStates {
			flush()
		}
	}

	flush()
	if pushed > 0 {
		logger.Success("sync contacts outgoing complete", "to", peer, "sent", pushed)
	}

	if s.masterKey(accountID) != nil {
		_ = s.sendNodesIfNeeded(ctx, accountID, peer)
	}
}

func (s *Syncer) connectAllNodes(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	local, err := s.localEntry()
	if err != nil {
		return
	}
	_, nodes, err := s.nodes.Load()
	if err != nil {
		return
	}
	for _, node := range nodes {
		if ctx.Err() != nil {
			return
		}
		peer := types.PeerID(node.GetPeerId())
		if peer == s.local || !s.activeNode(local, peer) || s.connect == nil {
			continue
		}
		peerID, err := peer.Decode()
		if err == nil && s.host.Network().Connectedness(peerID) == network.Connected {
			continue
		}
		connectCtx, cancel := context.WithTimeout(ctx, contactsSyncTimeout)
		err = s.connect.Connect(connectCtx, peer)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				logger.Warn("sync contacts outgoing connect failed", "to", peer, "error", err)
			}
			continue
		}
		logger.Success("sync contacts outgoing connect", "to", peer)
	}
}
