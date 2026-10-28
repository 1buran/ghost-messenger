package storage

import (
	"context"
	"path/filepath"
	"time"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/storage/events"
	"github.com/1buran/ghost-messenger/storage/messages"
	"github.com/1buran/ghost-messenger/storage/peers"
	"github.com/1buran/ghost-messenger/storage/rmbot"
	"github.com/1buran/ghost-messenger/storage/rooms"
	"github.com/1buran/ghost-messenger/storage/runtime"
	"github.com/1buran/ghost-messenger/storage/specs"
	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/types"
)

const storageDir = "badgerdb"

// Storage is a facade to lowe level stores - repositories.
// It should implement duplicates of all low-level methods to able forward specific actions
// to underlayed layer.
type Storage struct {
	db *badger.DB

	rooms    *rooms.Repo
	specs    *specs.Repo
	peers    *peers.Repo
	events   *events.Repo
	messages *messages.Repo
	rmbot    *rmbot.Repo
	runtime  *runtime.Repo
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

// StageRmbot records a pending removal of the contact.
func (s Storage) StageRmbot(id types.GhostID) error { return s.rmbot.Stage(id) }

// ConfirmRmbot marks a pending removal as confirmed and reports whether
// the contact has a removal entry.
func (s Storage) ConfirmRmbot(id types.GhostID) (bool, error) {
	return s.rmbot.Confirm(id)
}

// RmbotState returns the removal state of the contact.
func (s Storage) RmbotState(id types.GhostID) (sweeper.State, bool, error) {
	return s.rmbot.State(id)
}

// LoadRmbots iterates over every staged rmbot.
func (s Storage) LoadRmbots(fn func(id types.GhostID, state sweeper.State) bool) error {
	return s.rmbot.Load(fn)
}

// DeleteRmbot drops the removal entry.
func (s Storage) DeleteRmbot(id types.GhostID) error { return s.rmbot.Delete(id) }

// RmbotPending reports whether the contact has a staged rmbot removal.
func (s Storage) RmbotPending(id types.GhostID) bool {
	_, ok, err := s.rmbot.State(id)
	return err == nil && ok
}

// SaveRuntime stores runtime metadata under key.
func (s Storage) SaveRuntime(key string, value []byte) error { return s.runtime.Save(key, value) }

// LoadRuntime returns the runtime metadata under key and whether it exists.
func (s Storage) LoadRuntime(key string) ([]byte, bool, error) { return s.runtime.Load(key) }

// AcquireRuntime sets the runtime key with ttl unless it already exists.
func (s Storage) AcquireRuntime(key string, ttl time.Duration) (bool, error) {
	return s.runtime.Acquire(key, ttl)
}

// DeleteRuntime removes the runtime key.
func (s Storage) DeleteRuntime(key string) error { return s.runtime.Delete(key) }

// DeleteRuntimePrefix removes every runtime key under prefix.
func (s Storage) DeleteRuntimePrefix(prefix string) error { return s.runtime.DeletePrefix(prefix) }

// HasRuntimePrefix reports whether at least one runtime key exists under prefix.
func (s Storage) HasRuntimePrefix(prefix string) (bool, error) { return s.runtime.HasPrefix(prefix) }

// ScanRuntime iterates over the runtime keys under prefix.
func (s Storage) ScanRuntime(prefix string, fn func(key, value []byte) bool) error {
	return s.runtime.Scan(prefix, fn)
}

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

// SaveMessage stores one message and returns its cursor.
func (s Storage) SaveMessage(peer types.GhostID, id, data []byte, status msg.Status, direction msg.Direction) ([]byte, error) {
	return s.messages.Save(peer, id, data, status, direction)
}

// LoadMessages returns up to limit messages of the peer, oldest first.
func (s Storage) LoadMessages(peer types.GhostID, before []byte, limit int) ([]msg.Message, error) {
	return s.messages.Load(peer, before, limit)
}

// FeedMessages returns up to limit messages across all conversations, oldest first.
func (s Storage) FeedMessages(before []byte, limit int) ([]msg.Message, error) {
	return s.messages.Feed(before, limit)
}

// DeleteMessages removes every stored message of the peer.
func (s Storage) DeleteMessages(peer types.GhostID) error {
	return s.messages.Delete(peer)
}

// UpdateMessageStatus updates the delivery status of the message with the given ID.
func (s Storage) UpdateMessageStatus(id []byte, update func(current msg.Status) msg.Status) error {
	return s.messages.UpdateStatus(id, update)
}

// RawMessage returns the stored body of the message with the given protocol ID.
func (s Storage) RawMessage(id []byte) ([]byte, error) {
	return s.messages.RawMessage(id)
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
	s.messages = messages.New(db)
	s.rmbot = rmbot.New(db)
	s.runtime = runtime.New(db)
	go s.runBackgroundDBCompactor(ctx)

	return s, nil
}
