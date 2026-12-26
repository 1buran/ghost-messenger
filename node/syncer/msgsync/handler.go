package msgsync

import (
	"context"
	"time"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const syncTimeout = 15 * time.Second

// Handle reads one msglog sync request and writes one response.
func (s *Service) Handle(stream network.Stream) {
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(syncTimeout))

	remote := types.PeerID(stream.Conn().RemotePeer().String())
	request, err := protocol.ReadSyncMessagesRequest(stream)
	if err != nil {
		logger.Warn("sync messages incoming request failed", "from", remote, "error", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()

	response, err := s.Response(ctx, remote, request)
	if err != nil {
		logger.Warn("sync messages incoming request failed",
			"from", remote, "chat", request.GetChatId(), "error", err)
		return
	}
	if _, err := protocol.WriteSyncMessagesResponse(stream, response); err != nil {
		logger.Warn("sync messages outgoing response failed",
			"to", remote, "chat", request.GetChatId(), "error", err)
	}
}
