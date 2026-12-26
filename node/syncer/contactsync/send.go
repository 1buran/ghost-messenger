package contactsync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	libp2pproto "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func (s *Syncer) sendPush(ctx context.Context, peer types.PeerID, states []*protocol.GhostContact) error {
	frame := &protocol.GhostContactSync{
		Type:     protocol.GhostContactSync_PUSH,
		Contacts: states,
		Id:       protocol.NewMessageID(),
	}
	return s.sendContactFrame(ctx, peer, frame)
}

func (s *Syncer) sendAck(ctx context.Context, peer types.PeerID, acks []*protocol.GhostContactAck) error {
	frame := &protocol.GhostContactSync{
		Type: protocol.GhostContactSync_ACK,
		Acks: acks,
		Id:   protocol.NewMessageID(),
	}
	return s.sendContactFrame(ctx, peer, frame)
}

func (s *Syncer) sendPairContactsRequest(ctx context.Context, peer types.PeerID) error {
	frame := &protocol.GhostPairContacts{
		Type: protocol.GhostPairContacts_REQUEST,
		Id:   protocol.NewMessageID(),
	}
	return s.sendPairContactsFrame(ctx, peer, frame)
}

func (s *Syncer) sendPairContacts(ctx context.Context, peer types.PeerID, snapshot *protocol.GhostContactsSnapshot) error {
	frame := &protocol.GhostPairContacts{
		Type:     protocol.GhostPairContacts_SNAPSHOT,
		Snapshot: snapshot,
		Id:       snapshot.GetId(),
	}
	return s.sendPairContactsFrame(ctx, peer, frame)
}

func (s *Syncer) sendPairContactsError(ctx context.Context, peer types.PeerID, id, text string) {
	frame := &protocol.GhostPairContacts{
		Type:  protocol.GhostPairContacts_ERROR,
		Id:    id,
		Error: text,
	}
	if err := s.sendPairContactsFrame(ctx, peer, frame); err != nil {
		logger.Warn("sync contacts outgoing error response failed", "to", peer, "error", err)
	}
}

func (s *Syncer) sendPairContactsFrame(ctx context.Context, peer types.PeerID, frame *protocol.GhostPairContacts) error {
	signed, err := signPairContactsFrame(frame, s.deviceKey)
	if err != nil {
		return err
	}
	return s.sendFrame(ctx, peer, protocol.PairContactsStreamID, func(w io.Writer) (int, error) {
		return protocol.WritePairContacts(w, signed)
	})
}

func (s *Syncer) sendError(ctx context.Context, peer types.PeerID, id, text string) {
	frame := &protocol.GhostContactSync{
		Type:  protocol.GhostContactSync_ERROR,
		Id:    id,
		Error: text,
	}
	if err := s.sendContactFrame(ctx, peer, frame); err != nil {
		logger.Warn("sync contacts outgoing error response failed", "to", peer, "error", err)
	}
}

func (s *Syncer) sendNodesIfNeeded(ctx context.Context, accountID types.GhostID, peer types.PeerID) error {
	version, nodes, err := s.nodes.Load()
	if err != nil || version == 0 {
		return err
	}
	ackRaw, ok, err := s.runtime.LoadRuntime(nodesAckedKey(accountID, peer))
	if err != nil {
		return err
	}
	if ok && len(ackRaw) == 8 && binaryVersion(ackRaw) >= version {
		return nil
	}
	frame := &protocol.GhostNodesSync{
		Type:  protocol.GhostNodesSync_PUSH,
		Nodes: &protocol.GhostNodes{Version: version, Nodes: nodes},
		Id:    protocol.NewMessageID(),
	}
	if err := s.sendNodesFrame(ctx, peer, frame, true); err != nil {
		return err
	}
	logger.Success("sync nodes outgoing update", "to", peer, "version", version, "nodes", len(nodes))
	return nil
}

func (s *Syncer) sendNodesAck(ctx context.Context, peer types.PeerID, version uint64) error {
	frame := &protocol.GhostNodesSync{
		Type:         protocol.GhostNodesSync_ACK,
		AckedVersion: version,
		Id:           protocol.NewMessageID(),
	}
	if err := s.sendNodesFrame(ctx, peer, frame, false); err != nil {
		return err
	}
	logger.Info("sync nodes outgoing ack", "to", peer, "version", version)
	return nil
}

func (s *Syncer) sendContactFrame(ctx context.Context, peer types.PeerID, frame *protocol.GhostContactSync) error {
	signed, err := signContactFrame(frame, s.deviceKey)
	if err != nil {
		return err
	}
	return s.sendFrame(ctx, peer, protocol.SyncContactsStreamID, func(w io.Writer) (int, error) {
		return protocol.WriteSyncContacts(w, signed)
	})
}

func (s *Syncer) sendNodesFrame(ctx context.Context, peer types.PeerID, frame *protocol.GhostNodesSync, accountSign bool) error {
	var err error
	if accountSign {
		if s.accountKey == nil {
			return errors.New("account key is unavailable")
		}
		frame, err = signNodesFrame(frame, s.accountKey)
	} else {
		frame, err = signNodesFrame(frame, s.deviceKey)
	}
	if err != nil {
		return err
	}
	return s.sendFrame(ctx, peer, protocol.SyncNodesStreamID, func(w io.Writer) (int, error) {
		return protocol.WriteSyncNodes(w, frame)
	})
}

func (s *Syncer) sendFrame(ctx context.Context, peer types.PeerID, streamID string, write func(io.Writer) (int, error)) error {
	peerID, err := peer.Decode()
	if err != nil {
		return fmt.Errorf("failed to decode sync peer: %w", err)
	}
	stream, err := s.host.NewStream(ctx, peerID, libp2pproto.ID(streamID))
	if err != nil {
		return fmt.Errorf("failed to open sync stream: %w", err)
	}
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(contactsSyncTimeout))
	if _, err := write(stream); err != nil {
		return fmt.Errorf("failed to write sync frame: %w", err)
	}
	return nil
}
