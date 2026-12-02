package syncer

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// contactsSyncTimeout bounds one snapshot send.
	contactsSyncTimeout = 15 * time.Second
	// contactsVersionPrefix stores the last applied snapshot version per account.
	contactsVersionPrefix = "sync:contacts:"
)

var (
	// ErrContactsNotMaster reports a PULL_CONTACTS on a device that cannot issue snapshots.
	ErrContactsNotMaster = errors.New("contact sync is served by the account master only")
	// ErrContactsUnauthorized reports a sync peer that is not a device of the account.
	ErrContactsUnauthorized = errors.New("contact sync peer is not a device of the account")
	// ErrContactsSnapshotMissing reports a snapshot command without a snapshot.
	ErrContactsSnapshotMissing = errors.New("contact sync snapshot is missing")
)

// logger reports sync failures that have no caller to return them to.
var logger = logging.New("syncer")

// Store is the storage needed by contact sync: the local and remote device
// certificates and the last applied snapshot version.
type Store interface {
	LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error)
	LoadRuntime(key string) ([]byte, bool, error)
	SaveRuntime(key string, value []byte) error
}

// Roster is the contact state exchanged by contact sync.
type Roster interface {
	Snapshot() ([]contacts.Record, error)
	ApplySnapshot([]contacts.Record) error
}

// ContactsNotifier reports contact sync state changes to the UI.
type ContactsNotifier interface {
	ContactsStatus(synced bool)
}

// Connector resolves the account master through DHT before a pull. A secondary
// needs it after a restart, when the pairing connection no longer exists.
type Connector interface {
	Connect(ctx context.Context, peer types.PeerID) error
}

// ContactsSyncer serves the account contact snapshot to its devices and
// applies the snapshot received by a joining device. Only the account master
// can serve it.
type ContactsSyncer struct {
	host       host.Host
	local      types.PeerID
	accountKey crypto.PrivKey
	store      Store
	contacts   Roster
	notify     ContactsNotifier
	connect    Connector
}

// NewContactsSyncer returns a contact sync service. accountKey is nil on a
// secondary; that device can request and apply a snapshot but cannot issue one.
func NewContactsSyncer(
	h host.Host,
	local types.PeerID,
	accountKey crypto.PrivKey,
	store Store,
	roster Roster,
	notify ContactsNotifier,
	connect Connector,
) (*ContactsSyncer, error) {
	switch {
	case h == nil:
		return nil, errors.New("host is nil")
	case local == "":
		return nil, errors.New("local device id is empty")
	case store == nil:
		return nil, errors.New("contact sync store is nil")
	case roster == nil:
		return nil, errors.New("contact sync roster is nil")
	}
	return &ContactsSyncer{
		host:       h,
		local:      local,
		accountKey: accountKey,
		store:      store,
		contacts:   roster,
		notify:     notify,
		connect:    connect,
	}, nil
}

// Synced reports whether this device has completed the initial contact sync.
// The master is synced by definition; a secondary is synced only after the
// snapshot version was stored durably.
func (s *ContactsSyncer) Synced() bool {
	local, err := s.localEntry()
	if err != nil {
		return false
	}
	return s.masterKey(local) != nil || s.snapshotApplied(local)
}

// RestartRequired reports whether a paired secondary has applied the initial
// contact snapshot and still runs the pre-pairing process. The master never
// needs a restart, and a secondary does not need one before the snapshot.
func (s *ContactsSyncer) RestartRequired() bool {
	local, err := s.localEntry()
	if err != nil {
		return false
	}
	return s.masterKey(local) == nil && s.snapshotApplied(local)
}

// snapshotApplied reports whether the initial contact snapshot version is
// stored for the local account.
func (s *ContactsSyncer) snapshotApplied(local identity.Entry) bool {
	_, ok, err := s.store.LoadRuntime(contactsVersionKey(local.AccountID))
	return err == nil && ok
}

// NotifyStatus publishes the current contact sync state to the UI.
func (s *ContactsSyncer) NotifyStatus() {
	if s.notify == nil {
		return
	}
	s.notify.ContactsStatus(s.Synced())
}

// Handle reads one contact sync frame and dispatches it by message type. It
// never writes to the wire: handlers send their own one-frame streams.
func (s *ContactsSyncer) Handle(stream network.Stream) {
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(contactsSyncTimeout))

	frame, err := protocol.ReadSyncContacts(stream)
	if err != nil {
		logger.Warn("failed to read contact sync frame", "error", err)
		return
	}
	remote := types.PeerID(stream.Conn().RemotePeer().String())

	switch frame.GetType() {
	case protocol.GhostSyncContacts_PULL_CONTACTS:
		if err := s.handlePullContacts(remote); err != nil {
			logger.Warn("failed to serve contact snapshot", "peer", remote, "error", err)
		}
	case protocol.GhostSyncContacts_PUSH_CONTACTS:
		if err := s.handlePushContacts(remote, frame.GetSnapshot()); err != nil {
			logger.Warn("failed to apply contact snapshot", "peer", remote, "error", err)
		}
	case protocol.GhostSyncContacts_ACK:
		s.handleAck(remote, frame.GetId())
	case protocol.GhostSyncContacts_ERROR:
		s.handleError(remote, frame.GetId(), frame.GetError())
	default:
		logger.Warn("unsupported contact sync frame", "peer", remote, "type", frame.GetType())
	}
}

// PullContacts asks peer for the current contact snapshot. It sends one
// PULL_CONTACTS frame, closes the stream and returns; the PUSH_CONTACTS frame
// arrives later on a new inbound stream and is handled by Handle.
func (s *ContactsSyncer) PullContacts(peer types.PeerID) error {
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()
	return s.sendPullContacts(ctx, peer)
}

// RequestContacts resolves the account master by PeerID in DHT and sends one
// PULL_CONTACTS frame. It does not wait for or read the PUSH_CONTACTS reply.
func (s *ContactsSyncer) RequestContacts(ctx context.Context) error {
	local, err := s.localEntry()
	if err != nil {
		return err
	}
	if s.masterKey(local) != nil {
		return nil
	}
	if _, ok, err := s.store.LoadRuntime(contactsVersionKey(local.AccountID)); err != nil {
		return err
	} else if ok {
		return nil
	}

	masterID, err := identity.DevicePeerID(local.AccountPub)
	if err != nil {
		return err
	}
	if s.connect != nil {
		if err := s.connect.Connect(ctx, masterID); err != nil {
			logger.Warn("failed to find the account master in DHT", "peer", masterID, "error", err)
		}
	}
	return s.sendPullContacts(ctx, masterID)
}

// handlePullContacts answers a PULL_CONTACTS with the current account-signed
// snapshot. The snapshot is sent on a new stream; this handler never reads a
// reply.
func (s *ContactsSyncer) handlePullContacts(remote types.PeerID) error {
	local, err := s.localEntry()
	if err != nil {
		return err
	}
	accountKey := s.masterKey(local)
	if accountKey == nil {
		return ErrContactsNotMaster
	}
	if err := s.authorize(remote, local); err != nil {
		return err
	}

	records, err := s.contacts.Snapshot()
	if err != nil {
		return fmt.Errorf("failed to build contact snapshot: %w", err)
	}
	snapshot, err := IssueContactsSnapshot(
		accountKey,
		local.AccountID,
		records,
		uint64(time.Now().UnixNano()),
	)
	if err != nil {
		return err
	}
	if err := s.sendPushContacts(remote, snapshot); err != nil {
		return err
	}
	logger.Success("contact snapshot sent", "peer", remote, "count", len(records))
	return nil
}

// handlePushContacts applies a received PUSH_CONTACTS frame and sends a
// separate ACK frame. It does not read from the stream.
func (s *ContactsSyncer) handlePushContacts(remote types.PeerID, snapshot *protocol.GhostContactSnapshot) error {
	local, err := s.localEntry()
	if err != nil {
		return err
	}
	count, err := s.applySnapshot(local, snapshot)
	if err != nil {
		if sendErr := s.sendError(remote, snapshot.GetId(), "contact sync failed"); sendErr != nil {
			logger.Warn("failed to send contact sync error", "peer", remote, "error", sendErr)
		}
		return err
	}
	if err := s.sendAck(remote, snapshot.GetId()); err != nil {
		return err
	}
	logger.Success("contacts synced", "count", count)
	return nil
}

func (s *ContactsSyncer) handleAck(remote types.PeerID, id string) {
	logger.Success("contact snapshot acknowledged", "peer", remote, "id", id)
}

func (s *ContactsSyncer) handleError(remote types.PeerID, id string, text string) {
	logger.Warn("contact sync rejected by peer", "peer", remote, "id", id, "error", text)
}

func (s *ContactsSyncer) sendPullContacts(ctx context.Context, peer types.PeerID) error {
	return s.sendFrame(ctx, peer, &protocol.GhostSyncContacts{
		Type: protocol.GhostSyncContacts_PULL_CONTACTS,
	})
}

func (s *ContactsSyncer) sendPushContacts(peer types.PeerID, snapshot *protocol.GhostContactSnapshot) error {
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()
	return s.sendFrame(ctx, peer, &protocol.GhostSyncContacts{
		Type:     protocol.GhostSyncContacts_PUSH_CONTACTS,
		Snapshot: snapshot,
		Id:       snapshot.GetId(),
	})
}

func (s *ContactsSyncer) sendAck(peer types.PeerID, id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()
	return s.sendFrame(ctx, peer, &protocol.GhostSyncContacts{
		Type: protocol.GhostSyncContacts_ACK,
		Id:   id,
	})
}

func (s *ContactsSyncer) sendError(peer types.PeerID, id string, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()
	return s.sendFrame(ctx, peer, &protocol.GhostSyncContacts{
		Type:  protocol.GhostSyncContacts_ERROR,
		Id:    id,
		Error: text,
	})
}

// sendFrame writes exactly one frame on a new stream and closes it. It never
// reads from the stream.
func (s *ContactsSyncer) sendFrame(ctx context.Context, peer types.PeerID, frame *protocol.GhostSyncContacts) error {
	peerID, err := peer.Decode()
	if err != nil {
		return fmt.Errorf("failed to decode contact sync peer: %w", err)
	}
	stream, err := s.host.NewStream(ctx, peerID, protocol.SyncContactsStreamID)
	if err != nil {
		return fmt.Errorf("failed to open contact sync stream: %w", err)
	}
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(contactsSyncTimeout))

	if _, err := protocol.WriteSyncContacts(stream, frame); err != nil {
		return fmt.Errorf("failed to write contact sync frame: %w", err)
	}
	return nil
}

// applySnapshot verifies and applies a snapshot. A snapshot with a version not
// newer than the last applied one is acknowledged without rewriting the roster.
func (s *ContactsSyncer) applySnapshot(
	local identity.Entry,
	snapshot *protocol.GhostContactSnapshot,
) (int, error) {
	if snapshot == nil {
		return 0, ErrContactsSnapshotMissing
	}
	if snapshot.GetAccountId() != string(local.AccountID) {
		return 0, fmt.Errorf("%w: account id does not match the local device", ErrContactsUnauthorized)
	}
	records, err := VerifyContactsSnapshot(snapshot, local.AccountPub)
	if err != nil {
		return 0, err
	}

	key := contactsVersionKey(local.AccountID)
	current, ok, err := s.store.LoadRuntime(key)
	if err != nil {
		return 0, fmt.Errorf("failed to load contact snapshot version: %w", err)
	}
	if ok && len(current) == 8 && snapshot.GetVersion() <= binary.BigEndian.Uint64(current) {
		return len(records), nil
	}

	if err := s.contacts.ApplySnapshot(records); err != nil {
		return 0, fmt.Errorf("failed to apply contact snapshot: %w", err)
	}
	version := make([]byte, 8)
	binary.BigEndian.PutUint64(version, snapshot.GetVersion())
	if err := s.store.SaveRuntime(key, version); err != nil {
		return 0, fmt.Errorf("failed to save contact snapshot version: %w", err)
	}
	if s.notify != nil {
		s.notify.ContactsStatus(true)
	}
	return len(records), nil
}

// authorize checks that remote is a device of the same account as local.
func (s *ContactsSyncer) authorize(remote types.PeerID, local identity.Entry) error {
	cert, ok, err := s.store.LoadDevice(remote)
	if err != nil {
		return fmt.Errorf("failed to load remote device cert: %w", err)
	}
	if !ok {
		return ErrContactsUnauthorized
	}
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return fmt.Errorf("failed to verify remote device cert: %w", err)
	}
	if entry.DeviceID != remote || !entry.Matches(local.AccountID, local.AccountPub) {
		return ErrContactsUnauthorized
	}
	return nil
}

// localEntry loads and verifies the current local device certificate. During
// pairing the certificate is replaced while this process is still running, so
// it must be loaded on every operation rather than cached at construction.
func (s *ContactsSyncer) localEntry() (identity.Entry, error) {
	cert, ok, err := s.store.LoadDevice(s.local)
	if err != nil {
		return identity.Entry{}, fmt.Errorf("failed to load local device cert: %w", err)
	}
	if !ok {
		return identity.Entry{}, errors.New("local device cert is missing")
	}
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return identity.Entry{}, fmt.Errorf("failed to verify local device cert: %w", err)
	}
	if entry.DeviceID != s.local {
		return identity.Entry{}, errors.New("local device cert does not match the host")
	}
	return entry, nil
}

// masterKey returns the account key only when it belongs to the current local
// certificate. During onboarding a joining device still holds the temporary
// self-signed key it started with; after PAIR_ACCEPT that key no longer matches
// the account and must not be used to serve snapshots.
func (s *ContactsSyncer) masterKey(local identity.Entry) crypto.PrivKey {
	if s.accountKey == nil {
		return nil
	}
	derived, err := identity.AccountID(s.accountKey.GetPublic())
	if err != nil || derived != local.AccountID {
		return nil
	}
	return s.accountKey
}

func contactsVersionKey(accountID types.GhostID) string {
	return contactsVersionPrefix + string(accountID)
}
