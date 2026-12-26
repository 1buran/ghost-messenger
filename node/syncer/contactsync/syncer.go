// Package contactsync replicates contact states between account devices.
package contactsync

import (
	"context"
	"errors"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/node/syncer/state"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// contactsSyncTimeout bounds one sync send or receive.
	contactsSyncTimeout = 15 * time.Second
)

var (
	// ErrUnauthorized reports a sync peer that is not an active device of the account.
	ErrUnauthorized = errors.New("contact sync peer is not a device of the account")
	// ErrSnapshotMissing reports a snapshot response without a snapshot.
	ErrSnapshotMissing = errors.New("contact snapshot is missing")
)

// logger reports sync failures that have no caller to return them to.
var logger = logging.New("contactsync")

// Roster is the replicated contact state exchanged by contact sync.
type Roster interface {
	States() ([]contacts.State, error)
	MergeState(contacts.State) (contacts.State, bool, error)
	Alias(id types.GhostID) string
	SetAlias(id types.GhostID, alias string)
}

// Notifier reports contact sync state changes and account-device
// presence changes to the UI.
type Notifier interface {
	ContactsStatus(synced bool)
	ContactsMerged()
	Devices()
}

// SnapshotApplied reports the peer that supplied the bootstrap snapshot. It is
// an optional hook for the composition root; contact sync does not know what
// runs after the snapshot.
type SnapshotApplied interface {
	SnapshotApplied(accountID types.GhostID, peer types.PeerID)
}

// Connector resolves an account device through DHT before a sync attempt.
type Connector interface {
	Connect(ctx context.Context, peer types.PeerID) error
}

// Syncer replicates contact states between account devices. The account
// master owns only the nodes and the bootstrap snapshot; contact edits are
// accepted from every active device.
type Syncer struct {
	host       host.Host
	local      types.PeerID
	deviceKey  crypto.PrivKey
	accountKey crypto.PrivKey
	runtime    state.RuntimeStore
	roster     Roster
	notify     Notifier
	connect    Connector

	certsApplied func()

	acks    *state.ContactAcks
	devices *state.Devices
	nodes   *state.Nodes
}

// New returns a contact sync service. deviceKey signs every live frame;
// accountKey is present only on the master.
func New(
	h host.Host,
	local types.PeerID,
	deviceKey crypto.PrivKey,
	accountKey crypto.PrivKey,
	devices *state.Devices,
	nodes *state.Nodes,
	acks *state.ContactAcks,
	runtime state.RuntimeStore,
	roster Roster,
	notify Notifier,
	connect Connector,
) (*Syncer, error) {
	switch {
	case h == nil:
		return nil, errors.New("host is nil")
	case local == "":
		return nil, errors.New("local device id is empty")
	case deviceKey == nil:
		return nil, errors.New("local device key is nil")
	case devices == nil:
		return nil, errors.New("device registry is nil")
	case nodes == nil:
		return nil, errors.New("node registry is nil")
	case acks == nil:
		return nil, errors.New("contact acks is nil")
	case runtime == nil:
		return nil, errors.New("runtime store is nil")
	case roster == nil:
		return nil, errors.New("contact sync roster is nil")
	}
	return &Syncer{
		host:       h,
		local:      local,
		deviceKey:  deviceKey,
		accountKey: accountKey,
		runtime:    runtime,
		devices:    devices,
		nodes:      nodes,
		roster:     roster,
		notify:     notify,
		connect:    connect,
		acks:       acks,
	}, nil
}

// Synced reports whether this device has completed the initial contact sync.
func (s *Syncer) Synced() bool {
	local, err := s.localEntry()
	if err != nil {
		return false
	}
	return s.masterKey(local.AccountID) != nil || s.snapshotApplied(local.AccountID)
}

// RestartRequired reports whether a paired secondary has applied the initial
// contact snapshot and still runs the pre-pairing process.
func (s *Syncer) RestartRequired() bool {
	local, err := s.localEntry()
	if err != nil {
		return false
	}
	return s.masterKey(local.AccountID) == nil && s.snapshotApplied(local.AccountID)
}

// NotifyStatus publishes the current contact sync state to the UI.
func (s *Syncer) NotifyStatus() {
	if s.notify == nil {
		return
	}
	s.notify.ContactsStatus(s.Synced())
}

// SetCertsApplied installs a callback invoked after new contact device
// certificates are stored, so message sync can retry their events.
func (s *Syncer) SetCertsApplied(fn func()) {
	s.certsApplied = fn
}

// ContactChanged implements contacts.Observer. The state is already durable;
// this is a best-effort live push to the connected account devices.
func (s *Syncer) ContactChanged(contacts.State) {
	s.promoteWaitingCerts()
	if s.Synced() {
		if s.notify != nil {
			s.notify.ContactsMerged()
		}
		go s.gossipContactChanges()
	}
}

// Start owns the sync background work: it subscribes to libp2p connections and
// initializes the master node list. Discovery dials the stored account nodes;
// every successful connection pushes pending sync state. It is non-blocking;
// the bridge only calls Start.
func (s *Syncer) Start(ctx context.Context) {
	n := &network.NotifyBundle{
		ConnectedF: func(_ network.Network, conn network.Conn) {
			s.handleConnected(conn)
		},
		DisconnectedF: func(_ network.Network, conn network.Conn) {
			s.handleDisconnected(conn)
		},
	}
	s.host.Network().Notify(n)
	context.AfterFunc(ctx, func() {
		s.host.Network().StopNotify(n)
	})

	if err := s.RefreshNodes(); err != nil {
		logger.Warn("sync nodes init failed", "error", err)
	}
	s.promoteWaitingCerts()
}

func (s *Syncer) authorize(remote types.PeerID) (identity.Entry, identity.Entry, error) {
	remoteEntry, ok, err := s.devices.Verified(remote)
	if err != nil {
		return identity.Entry{}, identity.Entry{}, err
	}
	if !ok {
		return identity.Entry{}, identity.Entry{}, ErrUnauthorized
	}
	local, err := s.localEntry()
	if err != nil {
		return identity.Entry{}, identity.Entry{}, err
	}
	if !remoteEntry.Matches(local.AccountID, local.AccountPub) || !s.activeNode(local, remote) {
		return identity.Entry{}, identity.Entry{}, ErrUnauthorized
	}
	return local, remoteEntry, nil
}

func (s *Syncer) activeNode(local identity.Entry, peer types.PeerID) bool {
	version, nodes, err := s.nodes.Load()
	if err != nil {
		return false
	}
	if version == 0 || len(nodes) == 0 {
		// Existing installations predate the explicit nodes. The verified
		// device certificate is still the authority in that case.
		_, ok, err := s.devices.Load(peer)
		return err == nil && ok
	}
	for _, node := range nodes {
		if types.PeerID(node.GetPeerId()) != peer {
			continue
		}
		cert := node.GetCert()
		if cert == nil {
			return false
		}
		entry, err := identity.VerifyCert(cert)
		return err == nil && entry.Matches(local.AccountID, local.AccountPub)
	}
	return false
}

func (s *Syncer) purgeRemote(id types.GhostID) {
	purger, ok := s.roster.(interface{ Purge(types.GhostID) error })
	if !ok {
		return
	}
	go func() {
		if err := purger.Purge(id); err != nil {
			logger.Warn("sync contacts purge failed", "contact", id, "error", err)
		}
	}()
}

func (s *Syncer) localEntry() (identity.Entry, error) {
	entry, ok, err := s.devices.Verified(s.local)
	if err != nil {
		return identity.Entry{}, err
	}
	if !ok {
		return identity.Entry{}, errors.New("local device cert is missing")
	}
	return entry, nil
}

func (s *Syncer) masterKey(accountID types.GhostID) crypto.PrivKey {
	if s.accountKey == nil {
		return nil
	}
	derived, err := identity.AccountID(s.accountKey.GetPublic())
	if err != nil || derived != accountID {
		return nil
	}
	return s.accountKey
}
