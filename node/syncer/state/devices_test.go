package state

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

func TestDevicesVerified(t *testing.T) {
	t.Parallel()

	accountKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	deviceKey, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	deviceID, err := identity.DevicePeerID(deviceKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	cert, err := identity.IssueCert(accountKey, deviceKey.GetPublic(), "phone", false, time.Now())
	if err != nil {
		t.Fatal("❌", err)
	}
	devices := NewDevices(newFakeStore(cert))

	entry, ok, err := devices.Verified(deviceID)
	if err != nil || !ok {
		t.Fatalf("❌ Verified = (%+v, %v, %v), want verified entry", entry, ok, err)
	}
	if entry.DeviceID != deviceID {
		t.Fatalf("❌ Verified device = %s, want %s", entry.DeviceID, deviceID)
	}

	if _, ok, err := devices.Verified(types.PeerID("missing")); err != nil || ok {
		t.Fatalf("❌ missing Verified = (_, %v, %v), want not found", ok, err)
	}

	if err := devices.Save(types.PeerID("other"), cert); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok, err := devices.Verified(types.PeerID("other")); err == nil || ok {
		t.Fatal("❌ mismatched certificate was accepted")
	}
}
