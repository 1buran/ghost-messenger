package storage

import (
	"context"
	"path/filepath"
	"time"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/storage/events"
	"github.com/1buran/ghost-messenger/ghost/storage/peers"
	"github.com/1buran/ghost-messenger/ghost/storage/rooms"
	"github.com/1buran/ghost-messenger/ghost/storage/specs"
	"github.com/1buran/ghost-messenger/ghost/types"
)

const storageDir = "badgerdb"

type Storage struct {
	db *badger.DB

	ctx    context.Context
	cancel context.CancelFunc

	rooms  *rooms.Repo
	specs  *specs.Repo
	peers  *peers.Repo
	events *events.Repo
}

// rooms contract:
func (s Storage) SaveRoom(room string) error   { return s.rooms.Save(room) }
func (s Storage) DeleteRoom(room string) error { return s.rooms.Delete(room) }
func (s Storage) LoadRooms() ([]string, error) { return s.rooms.Load() }

// specs contract:
func (s Storage) DeleteSpec(id types.GhostID) error              { return s.specs.Delete(id) }
func (s Storage) LoadSpec(id types.GhostID) ([]byte, error)      { return s.specs.Load(id) }
func (s Storage) UpdateSpec(id types.GhostID, data []byte) error { return s.specs.Update(id, data) }

// peers contract:
func (s Storage) Alias(id types.GhostID) string                   { return s.peers.Alias(id) }
func (s Storage) AliasPeer(id types.PeerID) string                { return s.peers.AliasPeer(id) }
func (s Storage) IsPeerBot(id types.GhostID) bool                 { return s.peers.BotFlag(id) }
func (s Storage) DeletePeer(id types.GhostID) error               { return s.peers.Delete(id) }
func (s Storage) MarkPeerAsBot(id types.GhostID) error            { return s.peers.SetBotFlag(id) }
func (s Storage) SaveAlias(id types.GhostID, alias string) error  { return s.peers.SetAlias(id, alias) }
func (s Storage) BotFlag(id types.GhostID) bool                   { return s.peers.BotFlag(id) }
func (s Storage) SavePeer(id types.PeerID, bot bool) error        { return s.peers.Save(id, bot) }
func (s Storage) PeerSaved(id types.GhostID) bool                 { return s.peers.Exists(id) }
func (s Storage) GhostID(id types.PeerID) types.GhostID           { return peers.EncryptPeerID(id) }
func (s Storage) PeerNode(id types.GhostID) (types.PeerID, error) { return s.peers.Node(id) }

func (s Storage) LoadPeers(fn func(id types.GhostID, alias string, bot bool) bool) error {
	return s.peers.Load(fn)
}

// events contract:
func (s Storage) TrackEvent(prefix, tag string, data []byte) (id string, err error) {
	return s.events.Track(prefix, tag, data)
}
func (s Storage) TrackEventWithTTL(prefix, tag string, data []byte, ttl time.Duration) (id string, err error) {
	return s.events.TrackWithTTL(prefix, tag, data, ttl)
}
func (s Storage) IterEvents(prefix, tag, afterID []byte, fn events.IterFunc) error {
	return s.events.Iter(prefix, tag, afterID, fn)
}

// other:
func (s Storage) Database() *badger.DB { return s.db }
func (s Storage) runBackgroundDBCompactor() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			_ = s.db.RunValueLogGC(0.5)
		}
	}
}
func (s Storage) Close() error {
	s.cancel()
	return s.db.Close()
}

func InitStore(basePath string) (*Storage, error) {
	opts := badger.DefaultOptions(filepath.Join(basePath, storageDir)).
		WithLogger(nil) // disable flood of log messages

	opts.BlockCacheSize = 16 << 20
	opts.IndexCacheSize = 8 << 20
	opts.MemTableSize = 8 << 20
	opts.NumMemtables = 2
	opts.ValueLogFileSize = 16 << 20
	opts.CompactL0OnClose = true

	db, err := badger.Open(opts)
	if err != nil {
		return nil, err
	}

	s := &Storage{db: db}
	s.rooms = rooms.New(db)
	s.specs = specs.New(db)
	s.peers = peers.New(db)
	s.events = events.New(db)
	s.ctx, s.cancel = context.WithCancel(context.Background())

	go s.runBackgroundDBCompactor()

	return s, nil
}
