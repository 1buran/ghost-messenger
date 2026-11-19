package transfer

import (
	"context"
	"errors"
	"fmt"

	"github.com/libp2p/go-libp2p/core/connmgr"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	libp2pproto "github.com/libp2p/go-libp2p/core/protocol"

	"github.com/1buran/ghost-messenger/protocol"
)

// StreamHost opens file transfer streams and protects connections.
type StreamHost interface {
	NewStream(context.Context, peer.ID, ...libp2pproto.ID) (network.Stream, error)
	ConnManager() connmgr.ConnManager
}

// Repo returns the local file transfer for an incoming FILE message. It must
// only return transfers for saved contacts.
type Repo interface {
	Find(fileID string) (Transfer, error)
}

// Service sends and serves file transfer streams.
type Service struct {
	host   StreamHost
	repo   Repo
	cursor Cursor
}

// New returns a Service. All dependencies must be non-nil.
func New(host StreamHost, repo Repo, cursor Cursor) (*Service, error) {
	switch {
	case host == nil:
		return nil, errors.New("stream host is nil")
	case repo == nil:
		return nil, errors.New("repo is nil")
	case cursor == nil:
		return nil, errors.New("cursor is nil")
	}
	return &Service{host: host, repo: repo, cursor: cursor}, nil
}

// Send pushes one file to the peer. It resumes from the cursor and returns
// ResumeError when the receiver asks for a different offset.
func (s *Service) Send(ctx context.Context, t Transfer) error {
	t.configure()
	t, err := t.validate()
	if err != nil {
		return fmt.Errorf("invalid transfer: %w", err)
	}

	snd, sndCtx, err := newSender(ctx, s.host, s.cursor, t)
	if err != nil {
		return err
	}
	defer snd.close()

	return snd.transmit(sndCtx)
}

// StreamHandler returns the handler for incoming file transfer streams.
func (s *Service) StreamHandler() network.StreamHandler {
	return s.receive
}

func (s *Service) receive(stream network.Stream) {
	defer func() { _ = stream.Close() }()

	first := new(protocol.GhostFileChunk)
	if err := readFrame(stream, first); err != nil {
		logger.Warn("failed to read first file chunk", "error", err)
		return
	}

	ctrl := streamController{stream: stream}
	id := first.GetFileId()
	if id == "" {
		ctrl.sendError("", 0, "file id is empty")
		return
	}

	t, err := s.repo.Find(id)
	if err != nil {
		logger.Warn("file transfer not found", "file", id, "error", err)
		ctrl.sendError(id, 0, fmt.Sprintf("%v: %v", errNoFileTransfer, err))
		return
	}

	t.configure()
	t, err = t.validate()
	if err != nil {
		ctrl.sendError(id, 0, fmt.Sprintf("invalid file transfer: %v", err))
		return
	}
	if t.Peer != stream.Conn().RemotePeer() {
		logger.Warn("file stream from a wrong peer", "file", t.ID, "peer", stream.Conn().RemotePeer())
		ctrl.sendError(t.ID, 0, "wrong peer")
		return
	}

	rcv, err := newReceiver(t, s.cursor, ctrl)
	if err != nil {
		logger.Debug("file receive stopped", "file", t.ID, "error", err)
		return
	}
	defer rcv.close()

	chunk := first
	for {
		err := rcv.handleChunk(chunk)
		switch {
		case err == nil:
			chunk = new(protocol.GhostFileChunk)
			if err := readFrame(stream, chunk); err != nil {
				logger.Warn("file stream ended", "file", t.ID, "error", err)
				return
			}
		case errors.Is(err, errDone):
			return
		default:
			logger.Debug("file receive stopped", "file", t.ID, "error", err)
			return
		}
	}
}
