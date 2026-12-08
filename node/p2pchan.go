package node

import (
	"context"
	"errors"
	"fmt"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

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

// sendError tells the chat service whether a failed send can be retried. A
// network error is retryable; a broken peer ID or an oversized message is not.
type sendError struct {
	err       error
	permanent bool
}

func (e *sendError) Error() string   { return e.err.Error() }
func (e *sendError) Unwrap() error   { return e.err }
func (e *sendError) Permanent() bool { return e.permanent }

func permanentSendError(err error) error {
	return &sendError{err: err, permanent: true}
}

func retryableSendError(err error) error {
	return &sendError{err: err}
}

// Sign returns the device signature over payload for messages log proof.
func (c P2PChannel) Sign(payload []byte) ([]byte, error) {
	if c.priv == nil {
		return nil, errors.New("device key is nil")
	}
	sign, err := c.priv.Sign(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to sign messages log payload: %w", err)
	}
	return sign, nil
}

// Send signs an already marshaled message payload and writes it to peerID.
func (c P2PChannel) Send(ctx context.Context, payload []byte, peerID types.PeerID) error {
	sign, err := c.Sign(payload)
	if err != nil {
		return retryableSendError(fmt.Errorf("%w: %w", ErrWriteStream, err))
	}
	return c.SendSigned(ctx, payload, sign, peerID)
}

// SendSigned writes a payload with an existing device signature to peerID.
func (c P2PChannel) SendSigned(ctx context.Context, payload, sign []byte, peerID types.PeerID) error {
	if len(sign) == 0 {
		return permanentSendError(fmt.Errorf("%w: envelope sign is empty", ErrWriteStream))
	}
	peer, err := peerID.Decode()
	if err != nil {
		return permanentSendError(fmt.Errorf("%w: %w", ErrPeerAddress, err))
	}

	s, err := c.host.NewStream(ctx, peer, protocol.ChatStreamID)
	if err != nil {
		// A valid peer without addresses may appear through discovery later.
		return retryableSendError(fmt.Errorf("%w: %w", ErrOpenStream, err))
	}
	defer func() { _ = s.Close() }() // todo: check how we can keep alive it

	if _, err := protocol.WriteSignedPayload(s, payload, sign); err != nil {
		if errors.Is(err, protocol.ErrFrameTooLarge) {
			return permanentSendError(fmt.Errorf("%w: %w", ErrWriteStream, err))
		}
		return retryableSendError(fmt.Errorf("%w: %w", ErrWriteStream, err))
	}

	return nil
}

// Connected reports whether the peer has a live connection.
func (c P2PChannel) Connected(peerID types.PeerID) bool {
	peer, err := peerID.Decode()
	if err != nil || peer == "" {
		return false
	}
	return c.host.Network().Connectedness(peer) == network.Connected
}

// NewP2PChannel returns a channel that signs outgoing payloads with privKey.
// Device certificates travel separately on the device control stream.
func NewP2PChannel(h host.Host, privKey crypto.PrivKey) P2PChannel {
	return P2PChannel{host: h, priv: privKey}
}
