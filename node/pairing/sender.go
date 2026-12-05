package pairing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// pairingStageTimeout bounds one short one-frame stream.
	pairingStageTimeout = 10 * time.Second
	// completeAttempts is the maximum number of COMPLETE sends.
	completeAttempts = 100
	// completeRetryDelay is the wait between failed COMPLETE sends.
	completeRetryDelay = time.Second
)

// sender owns network writes for the pairing protocol.
type sender struct {
	host host.Host
}

func newSender(h host.Host) *sender {
	return &sender{host: h}
}

func (s *sender) hello(
	ctx context.Context,
	remote types.PeerID,
	addrs []multiaddr.Multiaddr,
	frame *protocol.GhostPairDevices,
) error {
	peerID, err := remote.Decode()
	if err != nil {
		return fmt.Errorf("failed to decode pairing peer id: %w", err)
	}

	// The token carries the joining device addresses. Seed them before the
	// first stream, because NewStream can only dial addresses it already knows.
	if len(addrs) > 0 {
		connectCtx, cancel := context.WithTimeout(ctx, pairingStageTimeout)
		err = s.host.Connect(connectCtx, peer.AddrInfo{ID: peerID, Addrs: addrs})
		cancel()
		if err != nil {
			return fmt.Errorf("failed to connect to pairing peer: %w", err)
		}
	}
	return s.send(ctx, remote, frame)
}

// send opens a new one-frame stream. NewStream reuses an existing connection
// or dials the peer from its peerstore addresses.
func (s *sender) send(
	ctx context.Context,
	remote types.PeerID,
	frame *protocol.GhostPairDevices,
) error {
	peerID, err := remote.Decode()
	if err != nil {
		return fmt.Errorf("failed to decode pairing peer id: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, pairingStageTimeout)
	defer cancel()

	stream, err := s.host.NewStream(ctx, peerID, protocol.PairDevicesStreamID)
	if err != nil {
		return fmt.Errorf("failed to open pairing stream: %w", err)
	}
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(pairingStageTimeout))

	if _, err := protocol.WritePairDevices(stream, frame); err != nil {
		return fmt.Errorf("failed to write pairing frame: %w", err)
	}
	return nil
}

func (s *sender) ack(remote types.PeerID, secret []byte) error {
	if err := s.send(context.Background(), remote, &protocol.GhostPairDevices{
		Type:   protocol.GhostPairDevices_PAIR_ACK,
		Secret: secret,
	}); err != nil {
		return fmt.Errorf("failed to send pairing ack: %w", err)
	}
	return nil
}

func (s *sender) accept(
	remote types.PeerID,
	secret []byte,
	cert *protocol.GhostDeviceCert,
) error {
	if err := s.send(context.Background(), remote, &protocol.GhostPairDevices{
		Type:   protocol.GhostPairDevices_PAIR_ACCEPT,
		Secret: secret,
		Cert:   cert,
	}); err != nil {
		return fmt.Errorf("failed to send pairing accept: %w", err)
	}
	return nil
}

// complete retries the final frame until the transport accepts it. The ACK is
// handled later by handleCompleteAck, not by this function.
func (s *sender) complete(remote types.PeerID, secret []byte) error {
	frame := &protocol.GhostPairDevices{
		Type:   protocol.GhostPairDevices_PAIR_COMPLETE,
		Secret: secret,
	}
	ctx, cancel := context.WithTimeout(context.Background(), pairingTTL)
	defer cancel()

	var lastErr error
	for attempt := 1; attempt <= completeAttempts; attempt++ {
		if ctx.Err() != nil {
			break
		}
		err := s.send(ctx, remote, frame)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt == completeAttempts {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(completeRetryDelay):
		}
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("failed to send pairing complete: %w", err)
	}
	if lastErr != nil {
		return fmt.Errorf("failed to send pairing complete: %w", lastErr)
	}
	return errors.New("failed to send pairing complete")
}

func (s *sender) reject(remote types.PeerID, secret []byte) {
	if err := s.send(context.Background(), remote, &protocol.GhostPairDevices{
		Type:   protocol.GhostPairDevices_PAIR_ERROR,
		Secret: secret,
	}); err != nil {
		logger.Warn("failed to send pairing error", "peer", remote, "error", err)
	}
}
