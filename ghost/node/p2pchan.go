package node

import (
	"context"
	"errors"
	"fmt"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
)

type P2PChannel struct {
	host host.Host
}

var (
	PeerAddressError = errors.New("wrong destination address")
	OpenStreamError  = errors.New("failed to open stream")
	WriteStreamError = errors.New("write to stream failure")
)

func (c P2PChannel) Send(ctx context.Context, msg *protocol.GhostMessage, to string) error {
	id, err := peer.Decode(to)
	if err != nil {
		return fmt.Errorf("%w: %v", PeerAddressError, err)
	}

	s, err := c.host.NewStream(ctx, id, protocol.StreamID)
	if err != nil {
		return fmt.Errorf("%w: %v", OpenStreamError, err)
	}
	defer s.Close() // todo: check how we can keep alive it

	if _, err := protocol.Write(s, msg); err != nil {
		return fmt.Errorf("%w: %v", WriteStreamError, err)
	}

	return nil
}

func NewP2PChannel(h host.Host) P2PChannel { return P2PChannel{host: h} }
