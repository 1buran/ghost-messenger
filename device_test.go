package ghost

import (
	"crypto/rand"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeCertStore struct {
	certs map[types.PeerID]*protocol.GhostDeviceCert
	saves int
}

func newFakeCertStore() *fakeCertStore {
	return &fakeCertStore{certs: make(map[types.PeerID]*protocol.GhostDeviceCert)}
}

func (f *fakeCertStore) LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	cert, ok := f.certs[id]
	return cert, ok, nil
}

func (f *fakeCertStore) SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error {
	f.certs[id] = cert
	f.saves++
	return nil
}

func newDeviceKey(t *testing.T) crypto.PrivKey {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	return key
}

func TestTruncateDeviceName(t *testing.T) {
	t.Parallel()

	if got := truncateDeviceName("  Pixel 7  "); got != "Pixel 7" {
		t.Fatalf("❌ truncateDeviceName() = %q, want Pixel 7", got)
	}

	long := strings.Repeat("я", identity.MaxDeviceName)
	got := truncateDeviceName(long)
	if len(got) > identity.MaxDeviceName {
		t.Fatalf("❌ truncateDeviceName() length = %d, want <= %d", len(got), identity.MaxDeviceName)
	}
	if !utf8.ValidString(got) {
		t.Fatal("❌ truncateDeviceName() returned invalid UTF-8")
	}
}

func TestFallbackDeviceName(t *testing.T) {
	t.Parallel()

	name := fallbackDeviceName("peer-1")
	parts := strings.Split(name, " ")
	if len(parts) != 2 {
		t.Fatalf("❌ fallbackDeviceName() = %q, want two parts", name)
	}
	if len(parts[1]) != 6 {
		t.Fatalf("❌ fallback suffix = %q, want 6 characters", parts[1])
	}
	wantSuffix := string(types.ShortID("peer-1"))[:6]
	if parts[1] != wantSuffix {
		t.Fatalf("❌ fallback suffix = %q, want %q", parts[1], wantSuffix)
	}
}

func TestLoadLocalCertIssuesAndReuses(t *testing.T) {
	t.Parallel()

	key := newDeviceKey(t)
	store := newFakeCertStore()
	cert, entry, err := loadLocalCert(store, key, "master", time.Unix(1, 0))
	if err != nil {
		t.Fatal("❌", err)
	}
	accountID, err := identity.AccountID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	if entry.AccountID != accountID {
		t.Fatalf("❌ account id = %q, want %q", entry.AccountID, accountID)
	}
	if store.saves != 1 {
		t.Fatalf("❌ saves = %d, want 1", store.saves)
	}

	again, againEntry, err := loadLocalCert(store, key, "ignored", time.Unix(2, 0))
	if err != nil {
		t.Fatal("❌", err)
	}
	if store.saves != 1 {
		t.Fatalf("❌ saves after reload = %d, want 1", store.saves)
	}
	if again.GetBody().GetIssuedAt() != cert.GetBody().GetIssuedAt() {
		t.Fatal("❌ the stored certificate was replaced on the second load")
	}
	if againEntry.AccountID != accountID {
		t.Fatalf("❌ reloaded account id = %q, want %q", againEntry.AccountID, accountID)
	}
}

func TestLoadLocalCertLoadsPairedCert(t *testing.T) {
	t.Parallel()

	account := newDeviceKey(t)
	device := newDeviceKey(t)
	deviceID, err := identity.DevicePeerID(device.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	cert, err := identity.IssueCert(account, device.GetPublic(), "linked", false, time.Unix(1, 0))
	if err != nil {
		t.Fatal("❌", err)
	}
	store := newFakeCertStore()
	store.certs[deviceID] = cert

	got, entry, err := loadLocalCert(store, device, "ignored", time.Unix(2, 0))
	if err != nil {
		t.Fatal("❌", err)
	}
	if got != cert {
		t.Fatal("❌ loadLocalCert returned a different certificate")
	}
	accountID, err := identity.AccountID(account.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	if entry.AccountID != accountID {
		t.Fatalf("❌ account id = %q, want %q", entry.AccountID, accountID)
	}
	if store.saves != 0 {
		t.Fatalf("❌ saves = %d, want 0", store.saves)
	}
}

func TestLoadLocalCertRejectsAnotherDevice(t *testing.T) {
	t.Parallel()

	account := newDeviceKey(t)
	device := newDeviceKey(t)
	other := newDeviceKey(t)
	deviceID, err := identity.DevicePeerID(device.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	cert, err := identity.IssueCert(account, other.GetPublic(), "other", false, time.Unix(1, 0))
	if err != nil {
		t.Fatal("❌", err)
	}
	store := newFakeCertStore()
	store.certs[deviceID] = cert

	if _, _, err := loadLocalCert(store, device, "ignored", time.Unix(2, 0)); err == nil {
		t.Fatal("❌ loadLocalCert accepted a certificate for another device")
	}
}
