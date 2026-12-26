package msgsync

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
	storemsglog "github.com/1buran/ghost-messenger/storage/msglog"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// syncBatchLimit bounds one request per chat so the worker rotates through
	// all chats instead of draining one large history first.
	syncBatchLimit = 50
	triggerLimit   = 32
)

// Store reads and writes the local msglog replica.
type Store interface {
	SeenVector(chat types.GhostID) (map[storemsglog.OriginKey]uint64, error)
	Have(chat types.GhostID, seen map[storemsglog.OriginKey]uint64) (storemsglog.HaveSet, error)
	AppendWait(event *protocol.GhostMessagesLog) error
	MoveSeenUp(chat types.GhostID, origin storemsglog.OriginKey) (uint64, error)
	SkipSeen(chat types.GhostID, origin storemsglog.OriginKey, seq uint64) error
}

// Contacts lists saved direct chats and checks whether an account is a chat peer.
type Contacts interface {
	All() iter.Seq[contacts.Contact]
	Saved(id types.GhostID) bool
}

// Syncer pulls msglog pages from connected devices.
type Syncer struct {
	host          host.Host
	account       types.GhostID
	devices       Devices
	store         Store
	noticeStore   NoticeStore
	notifications <-chan types.GhostID
	contacts      Contacts
	handler       Handler
	notifier      HistoryNotifier
	limit         uint32
	triggers      chan syncRequest
}

// NewSyncer returns a pull-based msglog syncer.
func NewSyncer(
	h host.Host,
	account types.GhostID,
	devices Devices,
	store Store,
	noticeStore NoticeStore,
	notifications <-chan types.GhostID,
	contacts Contacts,
	handler Handler,
	notifier HistoryNotifier,
) (*Syncer, error) {
	switch {
	case h == nil:
		return nil, errors.New("host is nil")
	case account == "":
		return nil, errors.New("local account is empty")
	case devices == nil:
		return nil, errors.New("device registry is nil")
	case store == nil:
		return nil, errors.New("msglog store is nil")
	case noticeStore == nil:
		return nil, errors.New("notice store is nil")
	case notifications == nil:
		return nil, errors.New("notification channel is nil")
	case contacts == nil:
		return nil, errors.New("contacts are nil")
	case handler == nil:
		return nil, errors.New("projection handler is nil")
	case notifier == nil:
		return nil, errors.New("history notifier is nil")
	}
	return &Syncer{
		host:          h,
		account:       account,
		devices:       devices,
		store:         store,
		noticeStore:   noticeStore,
		notifications: notifications,
		contacts:      contacts,
		handler:       handler,
		notifier:      notifier,
		limit:         syncBatchLimit,
		triggers:      make(chan syncRequest, triggerLimit),
	}, nil
}

// Start pulls current peers, reacts to new connections and processes history
// notices. Notices retry for a bounded time; presence remains the fallback.
func (s *Syncer) Start(ctx context.Context) {
	s.host.SetStreamHandler(protocol.SyncNoticeStreamID, s.HandleNotice)
	// TODO: coalesce repeated triggers per peer in the worker, or replace
	// ConnectedF with a host.EventBus subscription to
	// event.EvtPeerConnectednessChanged (see node/relay.go).
	notifiee := &network.NotifyBundle{
		ConnectedF: func(_ network.Network, conn network.Conn) {
			s.trigger(types.PeerID(conn.RemotePeer().String()))
		},
	}
	s.host.Network().Notify(notifiee)
	context.AfterFunc(ctx, func() {
		s.host.Network().StopNotify(notifiee)
	})

	go s.run(ctx)
	go s.runNotices(ctx)
	s.ResyncConnected()
}

// ResyncConnected queues a sync pass for every connected provider.
func (s *Syncer) ResyncConnected() {
	for _, id := range s.host.Network().Peers() {
		s.trigger(types.PeerID(id.String()))
	}
}

// trigger queues a full sync pass only for a verified device of this account
// or of a saved contact. Random DHT peers must not occupy the sync queue.
func (s *Syncer) trigger(provider types.PeerID) {
	entry, ok, err := s.devices.Verified(provider)
	if err != nil {
		logger.Warn("sync messages incoming request failed", "from", provider, "error", err)
		return
	}
	if !ok || len(s.chatsFor(entry.AccountID)) == 0 {
		return
	}
	s.enqueue(syncRequest{provider: provider})
}

func (s *Syncer) triggerChat(provider types.PeerID, chat types.GhostID) {
	s.enqueue(syncRequest{provider: provider, chat: chat})
}

func (s *Syncer) enqueue(request syncRequest) {
	if request.provider == "" {
		return
	}
	select {
	case s.triggers <- request:
	default:
		logger.Warn("sync messages incoming request queue full", "from", request.provider)
	}
}

func (s *Syncer) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case request := <-s.triggers:
			if request.all {
				events, err := request.syncAll()
				if request.done != nil {
					request.done <- syncResult{events: events, err: err}
				}
				continue
			}
			if _, err := s.syncProvider(ctx, s.account, request.provider, request.chat); err != nil {
				logger.Warn("sync messages incoming request failed", "from", request.provider, "error", err)
			}
		}
	}
}

func (s *Syncer) syncProvider(
	ctx context.Context,
	account types.GhostID,
	provider types.PeerID,
	chat types.GhostID,
) (syncStats, error) {
	entry, ok, err := s.devices.Verified(provider)
	if err != nil {
		return syncStats{}, fmt.Errorf("failed to verify provider: %w", err)
	}
	if !ok {
		return syncStats{}, nil
	}

	started := time.Now()
	if chat != "" {
		a, b, ok := domain.DirectChatAccounts(chat)
		if !ok || (account != a && account != b) {
			return syncStats{}, errors.New("notice chat is invalid")
		}
		if entry.AccountID != a && entry.AccountID != b {
			return syncStats{}, ErrUnauthorized
		}
		peer := a
		if peer == account {
			peer = b
		}
		stats := s.pullChats(ctx, account, provider, []types.GhostID{peer})
		s.logStats(provider, stats, time.Since(started))
		return stats, nil
	}

	chats := s.chatsFor(entry.AccountID)
	if len(chats) == 0 {
		return syncStats{}, nil
	}
	stats := s.pullChats(ctx, account, provider, chats)
	s.logStats(provider, stats, time.Since(started))
	return stats, nil
}

// SyncAllFor drains a newly paired account before its services are restarted.
// The account id comes from the verified contact snapshot, because Syncer still
// holds the temporary pre-pairing account at this point.
func (s *Syncer) SyncAllFor(
	ctx context.Context,
	account types.GhostID,
	provider types.PeerID,
) (int, error) {
	if account == "" || provider == "" {
		return 0, errors.New("account and provider are required")
	}
	return s.enqueueAll(ctx, func() (int, error) {
		return s.syncAccount(ctx, account, provider)
	})
}

func (s *Syncer) enqueueAll(ctx context.Context, syncAll func() (int, error)) (int, error) {
	done := make(chan syncResult, 1)
	request := syncRequest{all: true, syncAll: syncAll, done: done}
	// Phase 1: enqueue the request for the single sync worker. The send may
	// block while the worker queue is full, so cancellation is honored here.
	select {
	case s.triggers <- request:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	// Phase 2: the request is queued; wait for the worker to finish it. The
	// result channel is buffered, so a cancellation after enqueueing cannot
	// block the worker while it reports the result.
	select {
	case result := <-done:
		return result.events, result.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func (s *Syncer) syncAccount(
	ctx context.Context,
	account types.GhostID,
	provider types.PeerID,
) (int, error) {
	entry, ok, err := s.devices.Verified(provider)
	if err != nil {
		return 0, fmt.Errorf("failed to verify provider: %w", err)
	}
	if !ok || entry.AccountID != account {
		return 0, nil
	}
	chats := s.ownChats(account)
	if len(chats) == 0 {
		return 0, nil
	}
	stats := s.pullChats(ctx, account, provider, chats)
	s.logStats(provider, stats, 0)
	return stats.events, nil
}

type syncStats struct {
	chats  int
	events int
}

func (s *Syncer) logStats(provider types.PeerID, stats syncStats, elapsed time.Duration) {
	if stats.events == 0 {
		return
	}
	logger.Success("sync messages incoming request complete",
		"from", provider,
		"chats", stats.chats,
		"applied", stats.events,
		"duration", elapsed.Round(time.Millisecond))
}

func (s *Syncer) chatsFor(account types.GhostID) []types.GhostID {
	if account == s.account {
		return s.ownChats(account)
	}
	if s.contacts.Saved(account) {
		return []types.GhostID{account}
	}
	return nil
}

func (s *Syncer) ownChats(account types.GhostID) []types.GhostID {
	chats := make([]types.GhostID, 0)
	for contact := range s.contacts.All() {
		if contact.ID != "" && contact.ID != account {
			chats = append(chats, contact.ID)
		}
	}
	return chats
}

// pullChats gives every chat one page per round and keeps a chat in the
// rotation until the provider returns an empty page. A page may be shorter than
// the limit when the next event would exceed the sync frame budget.
func (s *Syncer) pullChats(
	ctx context.Context,
	account types.GhostID,
	provider types.PeerID,
	chats []types.GhostID,
) syncStats {
	stats := syncStats{}
	seenChats := make(map[types.GhostID]bool)
	notified := make(map[types.GhostID]bool)
	notify := func(peer types.GhostID) {
		if s.notifier == nil || !seenChats[peer] || notified[peer] {
			return
		}
		notified[peer] = true
		s.notifier.SyncMessages(peer)
	}
	pending := append([]types.GhostID(nil), chats...)
	for len(pending) > 0 {
		next := make([]types.GhostID, 0, len(pending))
		for _, peer := range pending {
			more, received, applied, err := s.pullPage(ctx, account, provider, peer)
			if err != nil {
				// A certificate announce may still be in flight on a fresh
				// connection. Retry the page once before dropping the chat.
				select {
				case <-ctx.Done():
					return stats
				case <-time.After(500 * time.Millisecond):
				}
				more, received, applied, err = s.pullPage(ctx, account, provider, peer)
			}
			chat := domain.DirectChatID(s.account, peer)
			if err != nil {
				logger.Warn("sync messages incoming request failed",
					"from", provider, "chat", chat, "error", err)
				notify(peer)
				continue
			}
			if applied > 0 {
				stats.events += applied
				if !seenChats[peer] {
					seenChats[peer] = true
					stats.chats++
				}
				args := []any{
					"from", provider,
					"chat", chat,
					"received", received,
					"applied", applied,
				}
				if received > applied {
					args = append(args, "skipped", received-applied)
				}
				logger.Info("sync messages incoming request", args...)
			}
			if more {
				next = append(next, peer)
			} else {
				notify(peer)
			}
		}
		pending = next
	}
	return stats
}

func (s *Syncer) pullPage(
	ctx context.Context,
	account types.GhostID,
	provider types.PeerID,
	peer types.GhostID,
) (bool, int, int, error) {
	chat := domain.DirectChatID(account, peer)
	if chat == "" {
		return false, 0, 0, errors.New("chat is empty")
	}

	seen, err := s.store.SeenVector(chat)
	if err != nil {
		return false, 0, 0, fmt.Errorf("failed to load seen vector: %w", err)
	}
	have, err := s.store.Have(chat, seen)
	if err != nil {
		return false, 0, 0, fmt.Errorf("failed to load have set: %w", err)
	}

	response, err := s.Fetch(ctx, provider, &protocol.SyncMessagesRequest{
		ChatId: string(chat),
		Limit:  s.limit,
		Seen:   seenCursors(seen),
		Have:   haveCursors(have),
	})
	if err != nil {
		return false, 0, 0, fmt.Errorf("failed to fetch msglog page: %w", err)
	}

	events := response.GetEvents()
	applied := 0
	skipped := 0
	for _, event := range events {
		if err := s.ingest(event, account); err != nil {
			if !errors.Is(err, ErrUnauthorized) {
				return false, 0, 0, fmt.Errorf("failed to import msglog event: %w", err)
			}
			if s.skipRevoked(chat, event) {
				skipped++
				continue
			}
			// A missing certificate may still arrive on a later connection.
			// Skip this event for the current page, but leave seen unchanged so
			// it can be retried once the device becomes verifiable.
			logger.Debug("sync messages skipped unauthorized event",
				"chat", chat, "device", event.GetDeviceId())
			continue
		}
		applied++
	}
	progress := applied + skipped
	return progress == len(events) && len(events) > 0, len(events), applied, nil
}

// skipRevoked advances the seen cursor over an event from a permanently
// revoked device. The event cannot be projected without its deleted
// certificate, and keeping the cursor behind it would make every sync pass
// fetch the same unusable page again.
func (s *Syncer) skipRevoked(chat types.GhostID, event *protocol.GhostMessagesLog) bool {
	blocked, err := s.devices.Blocked(types.PeerID(event.GetDeviceId()))
	if err != nil || !blocked {
		return false
	}
	message := new(protocol.GhostMessage)
	if err := proto.Unmarshal(event.GetPayload(), message); err != nil {
		return false
	}
	if message.GetOriginGen() == 0 || message.GetOriginSeq() == 0 {
		return false
	}
	origin := storemsglog.OriginKey{
		Account: types.GhostID(message.GetSenderId()),
		Device:  types.PeerID(event.GetDeviceId()),
		Gen:     message.GetOriginGen(),
	}
	if err := s.store.SkipSeen(chat, origin, message.GetOriginSeq()); err != nil {
		logger.Warn("sync messages skip revoked event failed",
			"chat", chat, "device", event.GetDeviceId(), "error", err)
		return false
	}
	logger.Debug("sync messages skipped revoked event",
		"chat", chat, "device", event.GetDeviceId(), "seq", message.GetOriginSeq())
	return true
}

// Fetch requests one msglog page from a provider over the libp2p host.
func (s *Syncer) Fetch(
	ctx context.Context,
	provider types.PeerID,
	request *protocol.SyncMessagesRequest,
) (*protocol.SyncMessagesResponse, error) {
	id, err := provider.Decode()
	if err != nil {
		return nil, fmt.Errorf("failed to decode provider: %w", err)
	}
	stream, err := s.host.NewStream(ctx, id, protocol.SyncMessagesStreamID)
	if err != nil {
		return nil, fmt.Errorf("failed to open msg sync stream: %w", err)
	}
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(syncTimeout))

	if _, err := protocol.WriteSyncMessagesRequest(stream, request); err != nil {
		return nil, fmt.Errorf("failed to write msg sync request: %w", err)
	}
	return protocol.ReadSyncMessagesResponse(stream)
}
