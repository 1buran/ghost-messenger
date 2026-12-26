package contactsync

import (
	"context"
	"time"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// Handle reads one contact sync frame and dispatches it by message type. It
// never writes on the same stream.
func (s *Syncer) Handle(stream network.Stream) {
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(contactsSyncTimeout))
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()

	remote := types.PeerID(stream.Conn().RemotePeer().String())
	frame, err := protocol.ReadSyncContacts(stream)
	if err != nil {
		logger.Warn("sync contacts incoming frame failed", "from", remote, "error", err)
		return
	}

	switch frame.GetType() {
	case protocol.GhostContactSync_PUSH:
		if !s.Synced() {
			return
		}
		s.handlePush(ctx, remote, frame)
	case protocol.GhostContactSync_ACK:
		s.handleAck(remote, frame)
	case protocol.GhostContactSync_ERROR:
		logger.Warn("sync contacts outgoing request failed", "to", remote, "id", frame.GetId(), "error", frame.GetError())
	default:
		logger.Warn("sync contacts incoming frame unsupported", "from", remote, "type", frame.GetType())
	}
}

func (s *Syncer) handlePush(ctx context.Context, remote types.PeerID, frame *protocol.GhostContactSync) {
	local, remoteEntry, err := s.authorize(remote)
	if err != nil {
		s.sendError(ctx, remote, frame.GetId(), "contact sync is not authorized")
		return
	}
	if err := verifyContactFrame(frame, remoteEntry.DevicePub); err != nil {
		logger.Warn("sync contacts incoming push failed", "from", remote, "error", err)
		return
	}
	if len(frame.GetContacts()) == 0 {
		return
	}

	acks := make([]*protocol.GhostContactAck, 0, len(frame.GetContacts()))
	newer := make([]*protocol.GhostContact, 0)
	applied := 0
	for _, incoming := range frame.GetContacts() {
		state, err := contactStateFromProto(incoming)
		if err != nil {
			logger.Warn("sync contacts incoming push failed", "from", remote, "error", err)
			continue
		}
		if err := ValidateState(state); err != nil {
			logger.Warn("sync contacts incoming push rejected", "from", remote, "contact", state.Record.ID, "error", err)
			continue
		}
		cur, changed, err := s.roster.MergeState(state)
		if err != nil {
			logger.Warn("sync contacts incoming push failed", "from", remote, "contact", state.Record.ID, "error", err)
			continue
		}
		if changed {
			applied++
		}
		if cur.Deleted() {
			s.purgeRemote(cur.Record.ID)
		}
		if err := s.acks.Register(local.AccountID, remote, cur.Record.ID, state.UpdatedAt); err != nil {
			logger.Warn("sync contacts incoming push failed", "from", remote, "error", err)
		}
		if !changed && cur.UpdatedAt > state.UpdatedAt {
			// The peer is behind: its ACK carries our timestamp, but it still
			// needs the actual state, so send it back.
			newer = append(newer, contactToProto(cur))
		}
		acks = append(acks, &protocol.GhostContactAck{
			ContactId: string(cur.Record.ID),
			UpdatedAt: cur.UpdatedAt,
		})
	}
	s.promoteWaitingCerts()
	logger.Info("sync contacts incoming push",
		"from", remote, "received", len(frame.GetContacts()), "applied", applied)
	if len(newer) > 0 {
		if err := s.sendPush(ctx, remote, newer); err != nil {
			logger.Warn("sync contacts outgoing push failed", "to", remote, "error", err)
		}
	}
	if len(acks) > 0 {
		if err := s.sendAck(ctx, remote, acks); err != nil {
			logger.Warn("sync contacts outgoing ack failed", "to", remote, "error", err)
		}
	}
}

func (s *Syncer) handleAck(remote types.PeerID, frame *protocol.GhostContactSync) {
	local, remoteEntry, err := s.authorize(remote)
	if err != nil {
		return
	}
	if err := verifyContactFrame(frame, remoteEntry.DevicePub); err != nil {
		return
	}
	for _, ack := range frame.GetAcks() {
		if ack.GetContactId() == "" || ack.GetUpdatedAt() == 0 {
			continue
		}
		if err := s.acks.Register(local.AccountID, remote, types.GhostID(ack.GetContactId()), ack.GetUpdatedAt()); err != nil {
			logger.Warn("sync contacts incoming ack failed", "from", remote, "error", err)
		}
	}
}
