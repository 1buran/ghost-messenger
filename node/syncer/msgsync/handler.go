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

	request, err := protocol.ReadSyncMessagesRequest(stream)
	if err != nil {
		logger.Warn("failed to read msg sync request", "error", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()

	remote := types.PeerID(stream.Conn().RemotePeer().String())
	response, err := s.Response(ctx, remote, request)
	if err != nil {
		logger.Warn("failed to serve msg sync request",
			"peer", remote, "chat", request.GetChatId(), "error", err)
		return
	}
	if _, err := protocol.WriteSyncMessagesResponse(stream, response); err != nil {
		logger.Warn("failed to write msg sync response", "peer", remote, "error", err)
	}
}
