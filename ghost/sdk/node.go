package sdk

import (
	"context"
	"iter"
	"log/slog"
	"time"

	"github.com/dgraph-io/badger/v4"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/storage/events"
	"github.com/1buran/ghost-messenger/ghost/storage/migrations"
	"github.com/1buran/ghost-messenger/ghost/types"
)

// Store is the storage surface exposed to SDK consumers.
type Store interface {
	Database() *badger.DB
	Close() error
	TrackEvent(prefix, tag string, data []byte) (id string, err error)
	TrackEventWithTTL(prefix, tag string, data []byte, ttl time.Duration) (id string, err error)
	IterEvents(prefix, tag, afterID []byte, fn events.IterFunc) error
}

// Roster is the contacts surface exposed to SDK consumers.
type Roster interface {
	PeerID(id types.GhostID) types.PeerID
	Alias(id types.GhostID) string
	PeerAddressMatch(peerID peer.ID, rawGhostID string) bool
	Add(id types.PeerID, bot bool) error
	All() iter.Seq[contacts.Contact]
	Delete(id types.GhostID)
	Saved(id types.GhostID) bool
}

// Compile-time checks: the concrete implementations must satisfy the public
// SDK contracts.
var (
	_ Store  = (*storage.Storage)(nil)
	_ Roster = (*contacts.Service)(nil)
)

// component identifies the SDK package in structured logs.
const component = "sdk"

// logger is the package logger, scoped with the component attribute. It is
// built once instead of on every call, which would clone the handler each time.
var logger = slog.Default().With("component", component)

func Init(ctx context.Context, storagePath string) (types.GhostID, crypto.PrivKey, host.Host, Roster, Store, error) {
	st, err := storage.InitStore(ctx, storagePath)
	if err != nil {
		return "", nil, nil, nil, nil, err
	}
	logger.Info("✓ storage initialized")

	migrations.Run(st,
		func(msg string) { logger.Info(msg) },
		func(msg string) { logger.Error(msg) })

	priv, err := node.LoadOrCreateKey(st)
	if err != nil {
		return "", nil, nil, nil, nil, err
	}
	logger.Info("✓ key loaded")

	rid, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		return "", nil, nil, nil, nil, err
	}
	logger.Info("✓ peer id extracted")

	id := st.GhostID(types.PeerID(rid.String()))
	roster := contacts.NewService(st)

	logger.Info("✓ roster service initialized")

	h, err := node.NewHost(priv, true)
	if err != nil {
		// todo: close the already-opened store before returning, otherwise the
		// caller gets a leaked BadgerDB handle on the error path.
		return "", nil, nil, nil, nil, err
	}
	logger.Info("✓ node started")

	return id, priv, h, roster, st, nil
}
