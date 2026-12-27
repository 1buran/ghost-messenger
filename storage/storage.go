package storage

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/dgraph-io/badger/v4"
	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/cache"
	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage/devices"
	"github.com/1buran/ghost-messenger/storage/events"
	"github.com/1buran/ghost-messenger/storage/meet"
	"github.com/1buran/ghost-messenger/storage/messages"
	"github.com/1buran/ghost-messenger/storage/msglog"
	"github.com/1buran/ghost-messenger/storage/nodes"
	"github.com/1buran/ghost-messenger/storage/peers"
	"github.com/1buran/ghost-messenger/storage/rmbot"
	"github.com/1buran/ghost-messenger/storage/rooms"
	"github.com/1buran/ghost-messenger/storage/runtime"
	"github.com/1buran/ghost-messenger/storage/settings"
	"github.com/1buran/ghost-messenger/storage/specs"
	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/types"
)

const (
	storageDir = "badgerdb"
	// contactNodesCacheTTL is the fallback lifetime of a contact-node list.
	contactNodesCacheTTL = 24 * time.Hour
	// contactNodesCacheLimit bounds the number of cached contact accounts.
	contactNodesCacheLimit = 256
)

type contactNodesEntry struct {
	nodes   []types.PeerID
	expires time.Time
}

// Expired reports whether the cached list should be reloaded.
func (e contactNodesEntry) Expired() bool {
	return !time.Now().Before(e.expires)
}

// Storage is a facade to lowe level stores - repositories.
// It should implement duplicates of all low-level methods to able forward specific actions
// to underlayed layer.
type Storage struct {
	db *badger.DB

	rooms    *rooms.Repo
	specs    *specs.Repo
	peers    *peers.Repo
	devices  *devices.Repo
	nodes    *nodes.Repo
	meet     *meet.Repo
	events   *events.Repo
	messages *messages.Repo
	msglog   *msglog.Log
	rmbot    *rmbot.Repo
	runtime  *runtime.Repo
	settings *settings.Repo

	cacheContactNodes   *cache.Cache[types.GhostID, contactNodesEntry]
	cacheContactNodesMu *sync.Mutex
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
func (s Storage) DeletePeer(id types.GhostID) error {
	if err := s.peers.Delete(id); err != nil {
		return err
	}
	s.invalidateContactNodesCache(id)
	return nil
}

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

// UpdateRuntime atomically updates the runtime metadata under key.
func (s Storage) UpdateRuntime(
	key string,
	fn func(old []byte, found bool) (next []byte, write bool, err error),
) error {
	return s.runtime.Update(key, fn)
}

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
func (s Storage) SavePeer(id types.PeerID, bot bool) error {
	if err := s.peers.Save(id, bot); err != nil {
		return err
	}
	s.invalidateContactNodesCache(s.GhostID(id))
	return nil
}

// SavePeerAs saves node under the explicit account id.
func (s Storage) SavePeerAs(id types.GhostID, node types.PeerID, bot bool) error {
	if err := s.peers.SaveAs(id, node, bot); err != nil {
		return err
	}
	s.invalidateContactNodesCache(id)
	return nil
}

// SaveAccountPub pins the account public key for the contact.
func (s Storage) SaveAccountPub(id types.GhostID, pub []byte) error {
	if err := s.peers.SaveAccountPub(id, pub); err != nil {
		return err
	}
	s.invalidateContactNodesCache(id)
	return nil
}

// AccountPub returns the pinned account public key and whether it exists.
func (s Storage) AccountPub(id types.GhostID) ([]byte, bool, error) {
	return s.peers.AccountPub(id)
}

// SaveDevice stores a verified device certificate.
func (s Storage) SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error {
	if err := s.devices.Save(id, cert); err != nil {
		return err
	}
	if body := cert.GetBody(); body != nil && body.GetAccountId() != "" {
		s.invalidateContactNodesCache(types.GhostID(body.GetAccountId()))
	}
	return nil
}

// LoadDevice returns the verified device certificate and whether it exists.
func (s Storage) LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	return s.devices.Load(id)
}

// LoadDevices iterates over all verified device certificates.
func (s Storage) LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error {
	return s.devices.List(fn)
}

// DeleteDevice removes the verified device certificate.
func (s Storage) DeleteDevice(id types.PeerID) error {
	accountID, ok := s.DeviceAccount(id)
	if err := s.devices.Delete(id); err != nil {
		return err
	}
	if ok {
		s.invalidateContactNodesCache(accountID)
	}
	return nil
}

// BlockDevice permanently forbids automatic certificate import for id.
func (s Storage) BlockDevice(id types.PeerID) error { return s.devices.Block(id) }

// SaveWaitingCert stores a contact device certificate until its contact state
// is known.
func (s Storage) SaveWaitingCert(
	account types.GhostID,
	id types.PeerID,
	cert *protocol.GhostDeviceCert,
) error {
	return s.devices.SaveWaitingCert(account, id, cert)
}

// DeleteWaitingCert removes a stored waiting contact device certificate.
func (s Storage) DeleteWaitingCert(account types.GhostID, id types.PeerID) error {
	return s.devices.DeleteWaitingCert(account, id)
}

// ListWaitingCerts iterates over waiting contact device certificates.
func (s Storage) ListWaitingCerts(
	fn func(account types.GhostID, id types.PeerID, cert *protocol.GhostDeviceCert) bool,
) error {
	return s.devices.ListWaitingCerts(fn)
}

// DeviceBlocked reports whether the device was revoked.
func (s Storage) DeviceBlocked(id types.PeerID) (bool, error) { return s.devices.Blocked(id) }

// SaveDeviceListVersion stores the newest applied account device-list version.
func (s Storage) SaveDeviceListVersion(account types.GhostID, version uint64) error {
	return s.devices.SaveListVersion(account, version)
}

// DeviceListVersion returns the newest applied account device-list version.
func (s Storage) DeviceListVersion(account types.GhostID) (uint64, error) {
	return s.devices.ListVersion(account)
}

// QueueDeviceRevoke stores a signed destroy frame until delivery.
func (s Storage) QueueDeviceRevoke(id types.PeerID, frame []byte) error {
	return s.devices.QueueRevoke(id, frame)
}

// LoadDeviceRevokes iterates over pending signed destroy frames.
func (s Storage) LoadDeviceRevokes(fn func(id types.PeerID, frame []byte) bool) error {
	return s.devices.LoadRevokes(fn)
}

// DeleteDeviceRevoke removes a delivered destroy frame.
func (s Storage) DeleteDeviceRevoke(id types.PeerID) error { return s.devices.DeleteRevoke(id) }

// LoadNodes returns the current master-owned account node list.
func (s Storage) LoadNodes() (uint64, []*protocol.GhostNode, error) {
	return s.nodes.LoadNodes()
}

// SaveNodes replaces the current master-owned account node list.
func (s Storage) SaveNodes(version uint64, nodes []*protocol.GhostNode) error {
	return s.nodes.SaveNodes(version, nodes)
}

// UpdateNodes atomically updates the master-owned account node list.
func (s Storage) UpdateNodes(
	fn func(version uint64, nodes []*protocol.GhostNode) (
		nextVersion uint64,
		nextNodes []*protocol.GhostNode,
		write bool,
		err error,
	),
) error {
	return s.nodes.UpdateNodes(fn)
}

// NodesVersion returns the stored node-list version.
func (s Storage) NodesVersion() (uint64, error) { return s.nodes.Version() }

// PeerSaved reports whether the contact exists in the peers repository.
func (s Storage) PeerSaved(id types.GhostID) bool { return s.peers.Exists(id) }

// DeviceAccount returns the account ID of a stored device certificate.
func (s Storage) DeviceAccount(id types.PeerID) (types.GhostID, bool) {
	cert, ok, err := s.devices.Load(id)
	if err != nil || !ok || cert.GetBody() == nil {
		return "", false
	}
	return types.GhostID(cert.GetBody().GetAccountId()), true
}

// ContactNodes returns the stored contact node, the devices with a certificate
// issued by the contact account, and the master device derived from the pinned
// account key. Duplicate nodes are returned once. The list is cached and
// invalidated by the writes that can change it. The returned slice is shared
// with the cache and must not be modified.
func (s Storage) ContactNodes(id types.GhostID) ([]types.PeerID, error) {
	if id == "" {
		return nil, nil
	}
	if s.cacheContactNodes == nil || s.cacheContactNodesMu == nil {
		return s.loadContactNodes(id)
	}

	s.cacheContactNodesMu.Lock()
	defer s.cacheContactNodesMu.Unlock()

	if entry, ok := s.cacheContactNodes.Get(id); ok && !entry.Expired() {
		return entry.nodes, nil
	}
	nodes, err := s.loadContactNodes(id)
	if err != nil {
		return nil, err
	}
	s.cacheContactNodes.Set(id, contactNodesEntry{
		nodes:   nodes,
		expires: time.Now().Add(contactNodesCacheTTL),
	})
	return nodes, nil
}

func (s Storage) loadContactNodes(id types.GhostID) ([]types.PeerID, error) {
	nodes := make([]types.PeerID, 0)
	seen := make(map[types.PeerID]struct{})
	if node, err := s.peers.Node(id); err == nil && node != "" {
		nodes = append(nodes, node)
		seen[node] = struct{}{}
	}
	err := s.devices.List(func(peerID types.PeerID, cert *protocol.GhostDeviceCert) bool {
		body := cert.GetBody()
		if body == nil || types.GhostID(body.GetAccountId()) != id {
			return true
		}
		if _, ok := seen[peerID]; ok {
			return true
		}
		nodes = append(nodes, peerID)
		seen[peerID] = struct{}{}
		return true
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load contact nodes: %w", err)
	}

	// Add the master node to the list of nodes used as message targets.
	pub, ok, err := s.peers.AccountPub(id)
	if err != nil {
		return nil, fmt.Errorf("failed to load account public key: %w", err)
	}
	if ok {
		accountPub, err := crypto.UnmarshalPublicKey(pub)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal account public key: %w", err)
		}
		master, err := identity.DevicePeerID(accountPub)
		if err != nil {
			return nil, fmt.Errorf("failed to derive master peer id: %w", err)
		}
		if _, exists := seen[master]; !exists {
			nodes = append(nodes, master)
		}
	}
	return nodes, nil
}

func (s Storage) invalidateContactNodesCache(id types.GhostID) {
	if s.cacheContactNodes == nil || s.cacheContactNodesMu == nil {
		return
	}
	s.cacheContactNodesMu.Lock()
	defer s.cacheContactNodesMu.Unlock()

	s.cacheContactNodes.Delete(id)
}

// ContactExists reports whether the node belongs to a saved contact.
func (s Storage) ContactExists(id types.PeerID) bool {
	if s.PeerSaved(s.GhostID(id)) {
		return true
	}
	accountID, ok := s.DeviceAccount(id)
	return ok && s.PeerSaved(accountID)
}

// AccountNode reports whether the node belongs to the stored account node list.
func (s Storage) AccountNode(id types.PeerID) bool {
	_, nodes, err := s.LoadNodes()
	if err != nil {
		return false
	}
	for _, node := range nodes {
		if types.PeerID(node.GetPeerId()) == id {
			return true
		}
	}
	return false
}

// GhostID returns the internal GhostID of the peer.
func (s Storage) GhostID(id types.PeerID) types.GhostID { return peers.EncryptPeerID(id) }

// PeerNode returns the peer ID of the contact.
func (s Storage) PeerNode(id types.GhostID) (types.PeerID, error) { return s.peers.Node(id) }

// LoadPeers iterates over saved peers.
func (s Storage) LoadPeers(fn func(id types.GhostID, alias string, bot bool) bool) error {
	return s.peers.Load(fn)
}

// LoadContactState returns the replicated state of one contact.
func (s Storage) LoadContactState(id types.GhostID) (contacts.State, bool, error) {
	return s.peers.LoadContactState(id)
}

// LoadContactStates returns every replicated contact state, including deleted
// contacts.
func (s Storage) LoadContactStates() ([]contacts.State, error) {
	return s.peers.LoadContactStates()
}

// MergeContactState applies a newer replicated contact state and updates its
// peer projection atomically.
func (s Storage) MergeContactState(in contacts.State) (contacts.State, bool, error) {
	out, changed, err := s.peers.MergeContactState(in)
	if err == nil {
		s.invalidateContactNodesCache(in.Record.ID)
	}
	return out, changed, err
}

// LoadTags returns the tags of the contact.
func (s Storage) LoadTags(id types.GhostID) ([]string, error) { return s.peers.LoadTags(id) }

// SaveTag adds a tag to the contact.
func (s Storage) SaveTag(id types.GhostID, tag string) error { return s.peers.SaveTag(id, tag) }

// DeleteTag removes a tag from the contact.
func (s Storage) DeleteTag(id types.GhostID, tag string) error { return s.peers.DeleteTag(id, tag) }

// SaveInMeet stores a pending incoming MEET request.
func (s Storage) SaveInMeet(id types.GhostID, node types.PeerID, alias string) error {
	return s.meet.SaveIn(id, node, alias)
}

// PopInMeet returns and removes a pending incoming MEET request.
func (s Storage) PopInMeet(id types.GhostID) (types.PeerID, string, bool, error) {
	return s.meet.PopIn(id)
}

// NextInMeet returns the first pending incoming MEET request.
func (s Storage) NextInMeet() (types.GhostID, types.PeerID, string, bool, error) {
	return s.meet.NextIn()
}

// EachInMeet iterates over pending incoming MEET requests.
func (s Storage) EachInMeet(fn func(id types.GhostID, alias string) bool) error {
	return s.meet.EachInMeet(fn)
}

// DeleteInMeet drops a pending incoming MEET request. A missing request is not an error.
func (s Storage) DeleteInMeet(id types.GhostID) error {
	return s.meet.DeleteIn(id)
}

// SaveOutMeet records that a MEET to the peer is pending.
func (s Storage) SaveOutMeet(id types.GhostID, node types.PeerID) error {
	return s.meet.SaveOut(id, node)
}

// EachOutMeet iterates over outgoing MEET requests and reports whether each was
// already acknowledged.
func (s Storage) EachOutMeet(fn func(id types.GhostID, node types.PeerID, delivered bool) bool) error {
	return s.meet.EachOutMeet(fn)
}

// MarkOutMeetDelivered records that the peer acknowledged the outgoing request.
func (s Storage) MarkOutMeetDelivered(id types.GhostID) (bool, error) {
	return s.meet.MarkOutDelivered(id)
}

// PopOutMeet atomically checks and removes an outgoing MEET request.
func (s Storage) PopOutMeet(id types.GhostID) (bool, error) {
	return s.meet.PopOut(id)
}

// IsRequestedMeet reports whether an outgoing MEET request is waiting for an answer.
func (s Storage) IsRequestedMeet(id types.GhostID) (bool, error) {
	return s.meet.IsRequested(id)
}

// DeleteInOutMeet drops both directions of the MEET handshake for the peer.
func (s Storage) DeleteInOutMeet(id types.GhostID) error {
	return s.meet.DeleteInOut(id)
}

// SaveAcceptMeet stores a pending outgoing MEET_ACCEPT.
func (s Storage) SaveAcceptMeet(id types.GhostID, node types.PeerID) error {
	return s.meet.SaveAccept(id, node)
}

// EachAcceptMeet iterates over pending outgoing MEET_ACCEPT answers.
func (s Storage) EachAcceptMeet(fn func(id types.GhostID, node types.PeerID) bool) error {
	return s.meet.EachAccept(fn)
}

// DeleteAcceptMeet drops a pending outgoing MEET_ACCEPT.
func (s Storage) DeleteAcceptMeet(id types.GhostID) error {
	return s.meet.DeleteAccept(id)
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

// SearchMessages returns up to limit stored messages accepted by keep, oldest first.
// prefilter checks raw bodies before their metadata is read.
func (s Storage) SearchMessages(peer types.GhostID, before []byte, limit int, prefilter func([]byte) bool, keep func(msg.Message) bool) ([]msg.Message, error) {
	return s.messages.Search(peer, before, limit, prefilter, keep)
}

// AroundMessages returns the messages surrounding cursor, oldest first.
func (s Storage) AroundMessages(peer types.GhostID, cursor []byte, older, newer int) ([]msg.Message, error) {
	return s.messages.Around(peer, cursor, older, newer)
}

// AfterMessages returns messages stored after the given message ID.
func (s Storage) AfterMessages(peer types.GhostID, after []byte, limit int) ([]msg.Message, error) {
	return s.messages.After(peer, after, limit)
}

// SaveSyncedMessage stores a replicated message without queueing it for send.
func (s Storage) SaveSyncedMessage(
	peer types.GhostID,
	id, data []byte,
	status msg.Status,
	direction msg.Direction,
) ([]byte, error) {
	return s.messages.SaveSynced(peer, id, data, status, direction)
}

// SaveDeletedMessage stores a deleted placeholder for a tombstoned message
// that arrived after its DELETE.
func (s Storage) SaveDeletedMessage(
	peer types.GhostID,
	id, data []byte,
	direction msg.Direction,
) error {
	return s.messages.SaveDeleted(peer, id, data, direction)
}

// UnqueueMessage removes one message from the outgoing queue.
func (s Storage) UnqueueMessage(id []byte) error { return s.messages.Unqueue(id) }

// HistoryMessage returns one row for history rendering, including deleted placeholders.
func (s Storage) HistoryMessage(id []byte) (msg.Message, error) {
	return s.messages.HistoryMessage(id)
}

// Message returns one stored message by ID, including its reactions.
func (s Storage) Message(id []byte) (msg.Message, error) {
	return s.messages.Message(id)
}

// DeleteMessages removes every stored message of the peer.
func (s Storage) DeleteMessages(peer types.GhostID) error {
	return s.messages.Delete(peer)
}

// UpdateMessageStatus updates the delivery status of the message with the given ID.
func (s Storage) UpdateMessageStatus(id []byte, update func(current msg.Status) msg.Status) error {
	return s.messages.UpdateStatus(id, update)
}

// MarkMessageDeleted wipes the message payload and marks it deleted. It returns
// messages.ErrNotSent when the message never left the outgoing queue.
func (s Storage) MarkMessageDeleted(id, data []byte) error {
	return s.messages.MarkDeleted(id, data)
}

// MarkMessageEdited replaces the message payload and marks it redacted. It
// returns messages.ErrNotSent when the peer needs no EDIT.
func (s Storage) MarkMessageEdited(id, data []byte) error {
	return s.messages.MarkEdited(id, data)
}

// StartMessageSend atomically moves a queued message to Sending.
func (s Storage) StartMessageSend(id []byte) (msg.QueuedMessage, bool, error) {
	return s.messages.StartSend(id)
}

// LoadQueuedMessageIDs returns the IDs of the peer's queued messages.
func (s Storage) LoadQueuedMessageIDs(peer types.GhostID) ([][]byte, error) {
	return s.messages.QueuedIDs(peer)
}

// AwaitMessageAck marks a message as written and waiting for an ACK.
func (s Storage) AwaitMessageAck(id []byte) error {
	return s.messages.MarkWaitForAck(id)
}

// RequeueMessage returns a message that was not delivered to the queue.
func (s Storage) RequeueMessage(id []byte) error {
	return s.messages.Requeue(id)
}

// FailMessage marks a message as permanently failed.
func (s Storage) FailMessage(id []byte) error {
	return s.messages.Fail(id)
}

// DeferMessageDelete records a DELETE tombstone before its target arrives.
func (s Storage) DeferMessageDelete(id []byte) error {
	return s.messages.DeferDelete(id)
}

// DeferMessageAck stores an ACK whose target has not arrived yet.
func (s Storage) DeferMessageAck(id []byte, from types.GhostID) error {
	return s.messages.DeferAck(id, from)
}

// ApplyDeferredMessageAcks applies deferred ACKs after the target is saved.
func (s Storage) ApplyDeferredMessageAcks(id []byte) error {
	return s.messages.ApplyDeferredAcks(id)
}

// MarkMessageDelivered applies an ACK from the peer and removes the queue index.
func (s Storage) MarkMessageDelivered(id []byte, from types.GhostID) error {
	return s.messages.MarkDelivered(id, from)
}

// MarkEditDelivered applies an EDIT ACK to the edited message.
func (s Storage) MarkEditDelivered(id []byte, from types.GhostID) error {
	return s.messages.MarkEditDelivered(id, from)
}

// SweepMessageQueue expires and requeues outgoing messages whose timeouts elapsed.
func (s Storage) SweepMessageQueue(now time.Time, ttl, sendingTimeout, ackTimeout time.Duration) (msg.SweepResult, error) {
	return s.messages.SweepQueue(now, ttl, sendingTimeout, ackTimeout)
}

// MsgLog returns the serialized msglog writer.
func (s Storage) MsgLog() *msglog.Log {
	return s.msglog
}

// MsgLogEvent returns a stored msglog event.
func (s Storage) MsgLogEvent(chat types.GhostID, messageID string) (*protocol.GhostMessagesLog, error) {
	return s.msglog.Event(chat, messageID)
}

// LoadMsgLog returns chat events not covered by seen, skipping have.
func (s Storage) LoadMsgLog(
	peer types.GhostID,
	seen map[msglog.OriginKey]uint64,
	have msglog.HaveSet,
	limit int,
) ([]*protocol.GhostMessagesLog, error) {
	return s.msglog.Load(peer, seen, have, limit)
}

// RawMessage returns the stored body of the message with the given protocol ID.
func (s Storage) RawMessage(id []byte) ([]byte, error) {
	return s.messages.RawMessage(id)
}

// EditVersion returns the newest applied edit version for a message.
func (s Storage) EditVersion(id []byte) (string, bool, error) {
	return s.messages.EditVersion(id)
}

// SetEditVersion records the newest applied edit version for a message.
func (s Storage) SetEditVersion(id []byte, eventID string) error {
	return s.messages.SetEditVersion(id, eventID)
}

// SaveEditControl records the target message of an EDIT control.
func (s Storage) SaveEditControl(editID, target string) error {
	return s.messages.SaveEditControl(editID, target)
}

// EditControlTarget returns the target message of an EDIT control.
func (s Storage) EditControlTarget(editID string) (string, error) {
	return s.messages.EditControlTarget(editID)
}

// SaveReaction stores the latest reaction code from the sender for msgID.
func (s Storage) SaveReaction(msgID string, from types.GhostID, code string) error {
	return s.messages.SaveReaction(msgID, from, code)
}

// SaveReactionEvent stores a versioned reaction state from a synced event.
func (s Storage) SaveReactionEvent(msgID string, from types.GhostID, code string, eventID string) error {
	return s.messages.SaveReactionEvent(msgID, from, code, eventID)
}

// DeleteReactionEvent stores a versioned reaction deletion from a synced event.
func (s Storage) DeleteReactionEvent(msgID string, from types.GhostID, eventID string) error {
	return s.messages.DeleteReactionEvent(msgID, from, eventID)
}

// Reaction returns the sender's current reaction code for msgID.
func (s Storage) Reaction(msgID string, from types.GhostID) (string, bool, error) {
	return s.messages.Reaction(msgID, from)
}

// DeleteReaction removes the sender's reaction from msgID.
func (s Storage) DeleteReaction(msgID string, from types.GhostID) error {
	return s.messages.DeleteReaction(msgID, from)
}

// LoadQuickReactionCodes returns the stored quick reaction codes.
func (s Storage) LoadQuickReactionCodes() ([]string, bool, error) {
	return s.settings.LoadQuickReactionCodes()
}

// SaveQuickReactionCodes stores the quick reaction codes.
func (s Storage) SaveQuickReactionCodes(codes []string) error {
	return s.settings.SaveQuickReactionCodes(codes)
}

// LoadNetwork returns the stored network preferences.
func (s Storage) LoadNetwork() (domain.Network, bool, error) {
	return s.settings.LoadNetwork()
}

// SaveNetwork stores the network preferences.
func (s Storage) SaveNetwork(network domain.Network) error {
	return s.settings.SaveNetwork(network)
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

// Close flushes the msglog and closes the underlying database.
func (s Storage) Close() error {
	if s.msglog != nil {
		s.msglog.Shutdown()
	}
	return s.db.Close()
}

// InitStore opens the BadgerDB store at basePath and starts the background compactor.
func InitStore(ctx context.Context, basePath string, observer func(types.GhostID)) (*Storage, error) {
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
	s.cacheContactNodes = cache.NewCache[types.GhostID, contactNodesEntry](contactNodesCacheLimit)
	s.cacheContactNodesMu = new(sync.Mutex)
	s.rooms = rooms.New(db)
	s.specs = specs.New(db)
	s.peers = peers.New(db)
	s.devices = devices.New(db)
	s.nodes = nodes.New(db)
	s.meet = meet.New(db)
	s.events = events.New(db)
	s.messages = messages.New(db)
	s.msglog = msglog.NewLog(msglog.New(db), observer)
	s.rmbot = rmbot.New(db)
	s.runtime = runtime.New(db)
	s.settings = settings.New(db)
	go s.msglog.Run(ctx)
	go s.runBackgroundDBCompactor(ctx)

	return s, nil
}
