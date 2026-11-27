package identity

import (
	"errors"
	"fmt"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// VerifyEntry checks a cert-less message against a device entry that was
// verified earlier. It does not re-check the certificate; the caller owns the
// trusted entry.
func VerifyEntry(in *protocol.Incoming, entry Entry) error {
	if in == nil || in.Message == nil {
		return errors.New("incoming message is nil")
	}
	if entry.AccountID == "" || entry.DeviceID == "" || entry.DevicePub == nil {
		return ErrNoDeviceEntry
	}
	if in.Message.SenderID() != entry.AccountID {
		return ErrSenderMismatch
	}
	if types.PeerID(in.Peer.String()) != entry.DeviceID {
		return ErrTransportMismatch
	}

	ok, err := entry.DevicePub.Verify(in.Payload, in.Sign)
	if err != nil {
		return errors.Join(protocol.ErrVerificationFailed, err)
	}
	if !ok {
		return fmt.Errorf("device %s: %w", entry.DeviceID, protocol.ErrVerificationFailed)
	}
	return nil
}
