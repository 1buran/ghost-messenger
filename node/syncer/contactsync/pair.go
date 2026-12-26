package contactsync

import (
	"context"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// markerPrefix stores the initial snapshot marker per account.
	markerPrefix = "sync:contacts:"
)

// HandlePairContacts serves the short post-pairing contacts bootstrap. It is
// separate from steady-state contact sync.
func (s *Syncer) HandlePairContacts(stream network.Stream) {
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(contactsSyncTimeout))
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()

	remote := types.PeerID(stream.Conn().RemotePeer().String())
	frame, err := protocol.ReadPairContacts(stream)
	if err != nil {
		logger.Warn("sync contacts incoming frame failed", "from", remote, "error", err)
		return
	}

	switch frame.GetType() {
	case protocol.GhostPairContacts_REQUEST:
		s.handlePairContactsRequest(ctx, remote, frame)
	case protocol.GhostPairContacts_SNAPSHOT:
		s.handlePairContacts(ctx, remote, frame)
	case protocol.GhostPairContacts_ERROR:
		logger.Warn("sync contacts outgoing request failed", "to", remote, "id", frame.GetId(), "error", frame.GetError())
	default:
		logger.Warn("sync contacts incoming frame unsupported", "from", remote, "type", frame.GetType())
	}
}

// PullContacts asks peer for the bootstrap snapshot. The pairing service calls
// it once after storing the new certificate; the snapshot arrives later on a
// separate inbound stream.
func (s *Syncer) PullContacts(peer types.PeerID) error {
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()
	return s.sendPairContactsRequest(ctx, peer)
}

// RequestContacts resolves the account master by PeerID in DHT and asks for the
// bootstrap snapshot. It does not wait for the response.
func (s *Syncer) RequestContacts(ctx context.Context) error {
	local, err := s.localEntry()
	if err != nil {
		return err
	}
	if s.masterKey(local.AccountID) != nil || s.snapshotApplied(local.AccountID) {
		return nil
	}

	masterID, err := identity.DevicePeerID(local.AccountPub)
	if err != nil {
		return err
	}
	if s.connect != nil {
		if err := s.connect.Connect(ctx, masterID); err != nil {
			logger.Warn("sync contacts outgoing connect failed", "to", masterID, "error", err)
		}
	}
	return s.sendPairContactsRequest(ctx, masterID)
}

func (s *Syncer) handlePairContactsRequest(ctx context.Context, remote types.PeerID, frame *protocol.GhostPairContacts) {
	local, remoteEntry, err := s.authorize(remote)
	if err != nil {
		s.sendPairContactsError(ctx, remote, frame.GetId(), "pair contacts is not authorized")
		return
	}
	if err := verifyPairContactsFrame(frame, remoteEntry.DevicePub); err != nil {
		s.sendPairContactsError(ctx, remote, frame.GetId(), "pair contacts request is not signed")
		return
	}
	accountKey := s.masterKey(local.AccountID)
	if accountKey == nil {
		s.sendPairContactsError(ctx, remote, frame.GetId(), "pair contacts is served by the master")
		return
	}
	snapshot, err := s.issueSnapshot(accountKey, local)
	if err != nil {
		logger.Warn("sync contacts outgoing snapshot failed", "to", remote, "error", err)
		s.sendPairContactsError(ctx, remote, frame.GetId(), "failed to build pair contacts")
		return
	}
	if err := s.sendPairContacts(ctx, remote, snapshot); err != nil {
		logger.Warn("sync contacts outgoing snapshot failed", "to", remote, "error", err)
		return
	}
	logger.Success("sync contacts outgoing snapshot", "to", remote,
		"contacts", len(snapshot.GetContacts()), "devices", len(snapshot.GetContactDeviceCerts()))
}

func (s *Syncer) handlePairContacts(ctx context.Context, remote types.PeerID, frame *protocol.GhostPairContacts) {
	snapshot := frame.GetSnapshot()
	if snapshot == nil {
		logger.Warn("sync contacts incoming snapshot failed", "from", remote, "error", ErrSnapshotMissing)
		return
	}
	local, err := s.localEntry()
	if err != nil {
		return
	}
	// The account signature over the snapshot is the bootstrap trust anchor.
	// The joiner may not know the master device certificate yet, so the device
	// frame signature is verified only when that certificate is available.
	remoteEntry, ok, err := s.devices.Verified(remote)
	if err != nil {
		logger.Warn("sync contacts incoming snapshot failed", "from", remote, "error", err)
		return
	}
	if ok {
		if err := verifyPairContactsFrame(frame, remoteEntry.DevicePub); err != nil {
			logger.Warn("sync contacts incoming snapshot failed", "from", remote, "error", err)
			return
		}
	}
	if err := VerifySnapshot(snapshot, local.AccountPub); err != nil {
		logger.Warn("sync contacts incoming snapshot failed", "from", remote, "error", err)
		return
	}
	if err := s.applySnapshot(local.AccountID, snapshot); err != nil {
		logger.Warn("sync contacts incoming snapshot failed", "from", remote, "error", err)
		return
	}
	logger.Success("sync contacts incoming snapshot", "from", remote,
		"contacts", len(snapshot.GetContacts()), "devices", len(snapshot.GetContactDeviceCerts()))
	for _, contact := range snapshot.GetContacts() {
		if err := s.acks.Register(
			local.AccountID, remote, types.GhostID(contact.GetId()), contact.GetUpdatedAt(),
		); err != nil {
			logger.Warn("sync contacts incoming snapshot ack failed", "from", remote, "error", err)
		}
	}
	states, err := s.roster.States()
	if err != nil {
		logger.Warn("sync contacts outgoing ack failed", "to", remote, "error", err)
		return
	}
	acks := make([]*protocol.GhostContactAck, 0, len(states))
	for _, state := range states {
		acks = append(acks, &protocol.GhostContactAck{
			ContactId: string(state.Record.ID),
			UpdatedAt: state.UpdatedAt,
		})
	}
	if len(acks) > 0 {
		if err := s.sendAck(ctx, remote, acks); err != nil {
			logger.Warn("sync contacts outgoing ack failed", "to", remote, "error", err)
		}
	}
	if nodes := snapshot.GetNodes(); nodes != nil && nodes.GetVersion() != 0 {
		if err := s.sendNodesAck(ctx, remote, nodes.GetVersion()); err != nil {
			logger.Warn("sync nodes outgoing ack failed", "to", remote, "error", err)
		}
	}
	if notifier, ok := s.notify.(SnapshotApplied); ok {
		notifier.SnapshotApplied(local.AccountID, remote)
	}
	if s.notify != nil {
		s.notify.ContactsStatus(true)
	}
	// Send only the local states that are newer than the snapshot; the snapshot
	// acknowledged the rest for this peer.
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), contactsSyncTimeout)
		defer cancel()
		s.gossipContactChangesTo(ctx, local.AccountID, remote)
	}()
	// The pair contacts payload just supplied the nodes. Connect to the other account
	// nodes now, because Start ran before the nodes was known.
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), contactsSyncTimeout)
		defer cancel()
		s.connectAllNodes(ctx)
	}()
}

func (s *Syncer) applySnapshot(accountID types.GhostID, snapshot *protocol.GhostContactsSnapshot) error {
	states, err := statesFromSnapshot(snapshot)
	if err != nil {
		return err
	}
	for _, state := range states {
		out, _, err := s.roster.MergeState(state)
		if err != nil {
			return fmt.Errorf("failed to merge snapshot contact: %w", err)
		}
		if out.Deleted() {
			s.purgeRemote(out.Record.ID)
		}
	}
	if alias := snapshot.GetAlias(); alias != "" {
		s.roster.SetAlias(accountID, alias)
	}
	if err := s.saveContactDeviceCerts(states, snapshot.GetContactDeviceCerts()); err != nil {
		return fmt.Errorf("failed to save snapshot contact devices: %w", err)
	}
	s.promoteWaitingCerts()
	if nodes := snapshot.GetNodes(); nodes != nil && nodes.GetVersion() != 0 {
		accepted, err := s.nodes.Apply(nodes.GetVersion(), nodes.GetNodes())
		if err != nil {
			return fmt.Errorf("failed to apply snapshot nodes: %w", err)
		}
		if accepted {
			if err := s.saveNodeCerts(nodes.GetNodes()); err != nil {
				return err
			}
			if err := s.pruneAccountCerts(accountID, nodes.GetNodes()); err != nil {
				logger.Warn("sync contacts prune failed", "error", err)
			}
		}
	}
	if err := s.runtime.SaveRuntime(markerKey(accountID), []byte{1}); err != nil {
		return fmt.Errorf("failed to store contact snapshot marker: %w", err)
	}
	return nil
}

func (s *Syncer) issueSnapshot(accountKey crypto.PrivKey, local identity.Entry) (*protocol.GhostContactsSnapshot, error) {
	states, err := s.roster.States()
	if err != nil {
		return nil, fmt.Errorf("failed to load contact states: %w", err)
	}
	nodes, err := s.masterNodes(local)
	if err != nil {
		return nil, err
	}
	return IssueSnapshot(accountKey, local.AccountID, s.roster.Alias(local.AccountID), states, nodes, s.contactDeviceCerts(states))
}

func markerKey(accountID types.GhostID) string { return markerPrefix + string(accountID) }

func (s *Syncer) snapshotApplied(accountID types.GhostID) bool {
	_, ok, err := s.runtime.LoadRuntime(markerKey(accountID))
	return err == nil && ok
}
