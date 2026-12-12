package identity

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/protocol"
)

const revokeDomain = "ghost/device-revoke/v1\x00"

// ErrRevokeSignature reports an invalid account signature over a revoke body.
var ErrRevokeSignature = errors.New("device revoke signature verification failed")

func revokePayload(body *protocol.GhostDeviceRevoke) ([]byte, error) {
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal device revoke: %w", err)
	}
	payload := make([]byte, 0, len(revokeDomain)+len(raw))
	payload = append(payload, revokeDomain...)
	return append(payload, raw...), nil
}

// IssueRevoke signs a device revocation with the account key.
func IssueRevoke(account crypto.PrivKey, body *protocol.GhostDeviceRevoke) ([]byte, error) {
	if account == nil {
		return nil, errors.New("account key is nil")
	}
	if body == nil {
		return nil, errors.New("device revoke is nil")
	}
	if body.GetAccountId() == "" || body.GetDeviceId() == "" {
		return nil, errors.New("device revoke identity is empty")
	}
	payload, err := revokePayload(body)
	if err != nil {
		return nil, err
	}
	sign, err := account.Sign(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to sign device revoke: %w", err)
	}
	return sign, nil
}

// VerifyRevoke checks the account signature and the account ID carried by a
// device revocation. The caller checks that DeviceId names the local device.
func VerifyRevoke(accountPub crypto.PubKey, body *protocol.GhostDeviceRevoke, sign []byte) error {
	if accountPub == nil || body == nil || len(sign) == 0 {
		return ErrRevokeSignature
	}
	accountID, err := AccountID(accountPub)
	if err != nil {
		return err
	}
	if body.GetAccountId() != string(accountID) {
		return ErrRevokeSignature
	}
	payload, err := revokePayload(body)
	if err != nil {
		return err
	}
	ok, err := accountPub.Verify(payload, sign)
	if err != nil || !ok {
		return ErrRevokeSignature
	}
	return nil
}
