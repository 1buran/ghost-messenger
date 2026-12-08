package msgsync

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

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
	for _, id := range s.host.Network().Peers() {
		s.trigger(types.PeerID(id.String()))
	}
}

func (s *Syncer) trigger(provider types.PeerID) {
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
		logger.Warn("msg sync trigger queue is full", "peer", request.provider)
	}
}

func (s *Syncer) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case request := <-s.triggers:
			if err := s.syncProvider(ctx, request.provider, request.chat); err != nil {
				logger.Warn("msg sync pass failed", "peer", request.provider, "error", err)
			}
		}
	}
}

func (s *Syncer) syncProvider(
	ctx context.Context,
	provider types.PeerID,
	chat types.GhostID,
) error {
	entry, ok, err := s.devices.Verified(provider)
	if err != nil {
		return fmt.Errorf("failed to verify provider: %w", err)
	}
	if !ok {
		return nil
	}

	started := time.Now()
	if chat != "" {
		a, b, ok := domain.DirectChatAccounts(chat)
		if !ok || (s.account != a && s.account != b) {
			return errors.New("notice chat is invalid")
		}
		if entry.AccountID != a && entry.AccountID != b {
			return ErrUnauthorized
		}
		peer := a
		if peer == s.account {
			peer = b
		}
		stats := s.pullChats(ctx, provider, []types.GhostID{peer})
		s.logStats(provider, stats, time.Since(started))
		return nil
	}

	chats := s.chatsFor(entry.AccountID)
	if len(chats) == 0 {
		return nil
	}
	stats := s.pullChats(ctx, provider, chats)
	s.logStats(provider, stats, time.Since(started))
	return nil
}

type syncStats struct {
	chats  int
	events int
}

func (s *Syncer) logStats(provider types.PeerID, stats syncStats, elapsed time.Duration) {
	if stats.events == 0 {
		return
	}
	logger.Success("msg sync complete",
		"peer", provider,
		"chats", stats.chats,
		"events", stats.events,
		"duration", elapsed.Round(time.Millisecond))
}

func (s *Syncer) chatsFor(account types.GhostID) []types.GhostID {
	if account == s.account {
		chats := make([]types.GhostID, 0)
		for contact := range s.contacts.All() {
			if contact.ID != "" && contact.ID != s.account {
				chats = append(chats, contact.ID)
			}
		}
		return chats
	}
	if s.contacts.Saved(account) {
		return []types.GhostID{account}
	}
	return nil
}

// pullChats gives every chat one page per round. A chat that returns a short
// page is caught up for this provider pass and leaves the remaining rounds; the
// next connection or startup pass includes it again.
func (s *Syncer) pullChats(
	ctx context.Context,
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
			more, count, err := s.pullPage(ctx, provider, peer)
			if err != nil {
				// A certificate announce may still be in flight on a fresh
				// connection. Retry the page once before dropping the chat.
				select {
				case <-ctx.Done():
					return stats
				case <-time.After(500 * time.Millisecond):
				}
				more, count, err = s.pullPage(ctx, provider, peer)
			}
			if err != nil {
				logger.Warn("msg sync chat failed", "peer", provider, "contact", peer, "error", err)
				notify(peer)
				continue
			}
			if count > 0 {
				stats.events += count
				if !seenChats[peer] {
					seenChats[peer] = true
					stats.chats++
				}
				logger.Info("msg sync chat",
					"peer", provider,
					"chat", domain.DirectChatID(s.account, peer),
					"events", count)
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
	provider types.PeerID,
	peer types.GhostID,
) (bool, int, error) {
	chat := domain.DirectChatID(s.account, peer)
	if chat == "" {
		return false, 0, errors.New("chat is empty")
	}

	seen, err := s.store.SeenVector(chat)
	if err != nil {
		return false, 0, fmt.Errorf("failed to load seen vector: %w", err)
	}
	have, err := s.store.Have(chat, seen)
	if err != nil {
		return false, 0, fmt.Errorf("failed to load have set: %w", err)
	}

	response, err := s.Fetch(ctx, provider, &protocol.SyncMessagesRequest{
		ChatId: string(chat),
		Limit:  s.limit,
		Seen:   seenCursors(seen),
		Have:   haveCursors(have),
	})
	if err != nil {
		return false, 0, fmt.Errorf("failed to fetch msglog page: %w", err)
	}

	events := response.GetEvents()
	for _, event := range events {
		if err := s.ingest(event); err != nil {
			return false, 0, fmt.Errorf("failed to import msglog event: %w", err)
		}
	}
	return len(events) >= int(s.limit), len(events), nil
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
