package identity

import (
	"errors"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/protocol"
)

func TestRevokeSignatureRoundTrip(t *testing.T) {
	t.Parallel()

	account, _, err := crypto.GenerateEd25519Key(nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	accountID, err := AccountID(account.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	body := &protocol.GhostDeviceRevoke{
		AccountId: string(accountID),
		DeviceId:  "peer-1",
		Version:   7,
	}
	sign, err := IssueRevoke(account, body)
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := VerifyRevoke(account.GetPublic(), body, sign); err != nil {
		t.Fatalf("❌ VerifyRevoke() error = %v", err)
	}
	body.DeviceId = "peer-2"
	if err := VerifyRevoke(account.GetPublic(), body, sign); !errors.Is(err, ErrRevokeSignature) {
		t.Fatalf("❌ tampered VerifyRevoke() error = %v, want %v", err, ErrRevokeSignature)
	}
}
