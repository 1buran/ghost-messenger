package identity

import (
	"errors"
	"fmt"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/types"
)

// AccountID returns the short external account ID for an account public key.
// It uses the same 11-character format as the legacy GhostID, so an account
// key that was previously a device key keeps its old GhostID.
func AccountID(pub crypto.PubKey) (types.GhostID, error) {
	if pub == nil {
		return "", errors.New("account public key is nil")
	}
	id, err := peer.IDFromPublicKey(pub)
	if err != nil {
		return "", fmt.Errorf("failed to derive account peer id: %w", err)
	}
	return types.ShortID(types.PeerID(id.String())), nil
}

// DevicePeerID returns the transport peer ID of a device public key.
func DevicePeerID(pub crypto.PubKey) (types.PeerID, error) {
	if pub == nil {
		return "", errors.New("device public key is nil")
	}
	id, err := peer.IDFromPublicKey(pub)
	if err != nil {
		return "", fmt.Errorf("failed to derive device peer id: %w", err)
	}
	return types.PeerID(id.String()), nil
}
