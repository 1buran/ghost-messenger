package msgsync

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	noticePrefix   = "sync:notice:"
	noticeAttempts = 100
	noticeTimeout  = 10 * time.Second
)

// NoticeStore persists coalesced history notifications between account devices.
type NoticeStore interface {
	SaveRuntime(key string, value []byte) error
	LoadRuntime(key string) ([]byte, bool, error)
	DeleteRuntime(key string) error
	ScanRuntime(prefix string, fn func(key, value []byte) bool) error
}

type syncResult struct {
	events int
	err    error
}

type syncRequest struct {
	provider types.PeerID
	chat     types.GhostID
	all      bool
	syncAll  func() (int, error)
	done     chan syncResult
}

// HandleNotice accepts a history notification and pulls the changed chat from
// the notifying device.
func (s *Syncer) HandleNotice(stream network.Stream) {
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(syncTimeout))

	remote := types.PeerID(stream.Conn().RemotePeer().String())
	notice, err := protocol.ReadSyncNotice(stream)
	if err != nil {
		logger.Warn("sync messages incoming request failed", "from", remote, "error", err)
		return
	}
	entry, ok, err := s.devices.Verified(remote)
	if err != nil || !ok || entry.AccountID != s.account {
		return
	}
	if chat := types.GhostID(notice.GetChatId()); chat != "" {
		s.triggerChat(remote, chat)
	}
}

func (s *Syncer) runNotices(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case chat := <-s.notifications:
			s.sendNotices(ctx, chat)
		case <-ticker.C:
			s.retryNotices(ctx)
		}
	}
}

func (s *Syncer) sendNotices(ctx context.Context, chat types.GhostID) {
	for _, peer := range s.connectedOwnPeers() {
		if err := s.sendNotice(ctx, peer, chat); err != nil {
			s.queueNotice(peer, chat)
		} else {
			_ = s.noticeStore.DeleteRuntime(noticeKey(peer, chat))
		}
	}
}

func (s *Syncer) sendNotice(ctx context.Context, peer types.PeerID, chat types.GhostID) error {
	id, err := peer.Decode()
	if err != nil {
		return fmt.Errorf("failed to decode notice peer: %w", err)
	}
	stream, err := s.host.NewStream(ctx, id, protocol.SyncNoticeStreamID)
	if err != nil {
		return fmt.Errorf("failed to open notice stream: %w", err)
	}
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(noticeTimeout))
	_, err = protocol.WriteSyncNotice(stream, &protocol.SyncNotice{ChatId: string(chat)})
	return err
}

func (s *Syncer) retryNotices(ctx context.Context) {
	type pendingNotice struct {
		key      string
		peer     types.PeerID
		chat     types.GhostID
		attempts int
	}
	pending := make([]pendingNotice, 0)
	err := s.noticeStore.ScanRuntime(noticePrefix, func(key, value []byte) bool {
		peer, chat, ok := parseNoticeKey(string(key))
		if !ok || !s.connectedOwnPeer(peer) {
			return true
		}
		attempts, _ := strconv.Atoi(string(value))
		pending = append(pending, pendingNotice{
			key: string(key), peer: peer, chat: chat, attempts: attempts,
		})
		return true
	})
	if err != nil {
		logger.Warn("sync messages notice scan failed", "error", err)
		return
	}
	for _, notice := range pending {
		if err := s.sendNotice(ctx, notice.peer, notice.chat); err == nil {
			_ = s.noticeStore.DeleteRuntime(notice.key)
			continue
		}
		notice.attempts++
		if notice.attempts >= noticeAttempts {
			_ = s.noticeStore.DeleteRuntime(notice.key)
			continue
		}
		_ = s.noticeStore.SaveRuntime(notice.key, []byte(strconv.Itoa(notice.attempts)))
	}
}

func (s *Syncer) queueNotice(peer types.PeerID, chat types.GhostID) {
	key := noticeKey(peer, chat)
	if _, ok, err := s.noticeStore.LoadRuntime(key); err != nil || ok {
		return
	}
	if err := s.noticeStore.SaveRuntime(key, []byte("0")); err != nil {
		logger.Warn("sync messages outgoing response failed", "to", peer, "chat", chat, "error", err)
	}
}

func (s *Syncer) connectedOwnPeers() []types.PeerID {
	peers := make([]types.PeerID, 0)
	for _, id := range s.host.Network().Peers() {
		peer := types.PeerID(id.String())
		entry, ok, err := s.devices.Verified(peer)
		if err == nil && ok && entry.AccountID == s.account {
			peers = append(peers, peer)
		}
	}
	return peers
}

func (s *Syncer) connectedOwnPeer(peer types.PeerID) bool {
	entry, ok, err := s.devices.Verified(peer)
	return err == nil && ok && entry.AccountID == s.account && s.connected(peer)
}

func (s *Syncer) connected(peer types.PeerID) bool {
	id, err := peer.Decode()
	if err != nil {
		return false
	}
	return s.host.Network().Connectedness(id) == network.Connected
}

func noticeKey(peer types.PeerID, chat types.GhostID) string {
	return noticePrefix + string(peer) + ":" + string(chat)
}

func parseNoticeKey(key string) (types.PeerID, types.GhostID, bool) {
	rest, ok := strings.CutPrefix(key, noticePrefix)
	if !ok {
		return "", "", false
	}
	peer, chat, ok := strings.Cut(rest, ":")
	if !ok || peer == "" || chat == "" {
		return "", "", false
	}
	a, b, ok := domain.DirectChatAccounts(types.GhostID(chat))
	if !ok || a == "" || b == "" {
		return "", "", false
	}
	return types.PeerID(peer), types.GhostID(chat), true
}
