package node

import (
	"context"
	"errors"
	"fmt"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/types"
)

type P2PChannel struct {
	host host.Host
	priv crypto.PrivKey
}

var (
	PeerAddressError = errors.New("wrong destination address")
	OpenStreamError  = errors.New("failed to open stream")
	WriteStreamError = errors.New("write to stream failure")
)

func (c P2PChannel) Send(ctx context.Context, msg *protocol.GhostMessage, peerID types.PeerID) error {
	peer, err := peerID.Decode()
	if err != nil {
		return fmt.Errorf("%w: %w", PeerAddressError, err) // BUG: при отправке вылазит эта ошибка, но сообщение доходит
	}

	s, err := c.host.NewStream(ctx, peer, protocol.StreamID)
	if err != nil {
		return fmt.Errorf("%w: %w", OpenStreamError, err)
	}
	defer s.Close() // todo: check how we can keep alive it

	if _, err := protocol.Write(s, msg, c.priv); err != nil {
		return fmt.Errorf("%w: %w", WriteStreamError, err)
	}

	return nil
}

func NewP2PChannel(h host.Host, privKey crypto.PrivKey) P2PChannel {
	return P2PChannel{host: h, priv: privKey}
}
