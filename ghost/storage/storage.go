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

	rooms  *rooms.Repo
	specs  *specs.Repo
	peers  *peers.Repo
	events *events.Repo
}

// SaveRoom adds a room to the rooms repository.
func (s Storage) SaveRoom(room string) error { return s.rooms.Save(room) }

// DeleteRoom removes a room from the rooms repository.
func (s Storage) DeleteRoom(room string) error { return s.rooms.Delete(room) }

// LoadRooms returns all saved rooms.
func (s Storage) LoadRooms() ([]string, error) { return s.rooms.Load() }

// DeleteSpec deletes the bot spec for id.
func (s Storage) DeleteSpec(id types.GhostID) error { return s.specs.Delete(id) }

// LoadSpec returns the bot spec for id.
func (s Storage) LoadSpec(id types.GhostID) ([]byte, error) { return s.specs.Load(id) }

// UpdateSpec saves the bot spec for id.
func (s Storage) UpdateSpec(id types.GhostID, data []byte) error { return s.specs.Update(id, data) }

// Alias returns the alias of the contact id.
func (s Storage) Alias(id types.GhostID) string { return s.peers.Alias(id) }

// AliasPeer returns the alias of the peer id.
func (s Storage) AliasPeer(id types.PeerID) string { return s.peers.AliasPeer(id) }

// IsPeerBot reports whether the contact is a bot.
func (s Storage) IsPeerBot(id types.GhostID) bool { return s.peers.BotFlag(id) }

// DeletePeer removes the contact from the peers repository.
func (s Storage) DeletePeer(id types.GhostID) error { return s.peers.Delete(id) }

// MarkPeerAsBot marks the contact as a bot.
func (s Storage) MarkPeerAsBot(id types.GhostID) error { return s.peers.SetBotFlag(id) }

// SaveAlias saves the alias of the contact.
func (s Storage) SaveAlias(id types.GhostID, alias string) error { return s.peers.SetAlias(id, alias) }

// BotFlag reports whether the contact is marked as a bot.
func (s Storage) BotFlag(id types.GhostID) bool { return s.peers.BotFlag(id) }

// SavePeer saves the peer with the given bot flag.
func (s Storage) SavePeer(id types.PeerID, bot bool) error { return s.peers.Save(id, bot) }

// PeerSaved reports whether the contact exists in the peers repository.
func (s Storage) PeerSaved(id types.GhostID) bool { return s.peers.Exists(id) }

// GhostID returns the internal GhostID of the peer.
func (s Storage) GhostID(id types.PeerID) types.GhostID { return peers.EncryptPeerID(id) }

// PeerNode returns the peer ID of the contact.
func (s Storage) PeerNode(id types.GhostID) (types.PeerID, error) { return s.peers.Node(id) }

// LoadPeers iterates over saved peers.
func (s Storage) LoadPeers(fn func(id types.GhostID, alias string, bot bool) bool) error {
	return s.peers.Load(fn)
}

// TrackEvent saves an event under the given prefix and tag.
func (s Storage) TrackEvent(prefix, tag string, data []byte) (id string, err error) {
	return s.events.Track(prefix, tag, data)
}

// TrackEventWithTTL saves an event with a time-to-live.
func (s Storage) TrackEventWithTTL(prefix, tag string, data []byte, ttl time.Duration) (id string, err error) {
	return s.events.TrackWithTTL(prefix, tag, data, ttl)
}

// IterEvents iterates over tracked events.
func (s Storage) IterEvents(prefix, tag, afterID []byte, fn events.IterFunc) error {
	return s.events.Iter(prefix, tag, afterID, fn)
}

// Database returns the underlying BadgerDB.
func (s Storage) Database() *badger.DB { return s.db }
func (s Storage) runBackgroundDBCompactor(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.db.RunValueLogGC(0.5)
		}
	}
}

// Close closes the underlying database.
func (s Storage) Close() error {
	return s.db.Close()
}

// InitStore opens the BadgerDB store at basePath and starts the background compactor.
func InitStore(ctx context.Context, basePath string) (*Storage, error) {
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
	go s.runBackgroundDBCompactor(ctx)

	return s, nil
}
