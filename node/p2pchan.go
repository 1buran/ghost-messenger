package node

import (
	"context"
	"errors"
	"fmt"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type P2PChannel struct {
	host host.Host
	priv crypto.PrivKey
}

var (
	ErrPeerAddress = errors.New("wrong destination address")
	ErrOpenStream  = errors.New("failed to open stream")
	ErrWriteStream = errors.New("write to stream failure")
)

// Send writes an already marshaled message payload to peerID.
func (c P2PChannel) Send(ctx context.Context, payload []byte, peerID types.PeerID) error {
	peer, err := peerID.Decode()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrPeerAddress, err) // BUG: this error appears on send, but the message is delivered anyway
	}

	s, err := c.host.NewStream(ctx, peer, protocol.StreamID)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrOpenStream, err)
	}
	defer func() { _ = s.Close() }() // todo: check how we can keep alive it

	if _, err := protocol.WritePayload(s, payload, c.priv); err != nil {
		return fmt.Errorf("%w: %w", ErrWriteStream, err)
	}

	return nil
}

func NewP2PChannel(h host.Host, privKey crypto.PrivKey) P2PChannel {
	return P2PChannel{host: h, priv: privKey}
}
