package identity

import (
	"bytes"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func newTestKey(tb testing.TB) crypto.PrivKey {
	tb.Helper()

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		tb.Fatalf("failed to generate key: %v", err)
	}
	return priv
}

func newTestPeerID(tb testing.TB, pub crypto.PubKey) peer.ID {
	tb.Helper()

	id, err := peer.IDFromPublicKey(pub)
	if err != nil {
		tb.Fatalf("failed to derive peer id: %v", err)
	}
	return id
}

func newTestCert(tb testing.TB, account crypto.PrivKey, device crypto.PubKey) *protocol.GhostDeviceCert {
	tb.Helper()

	cert, err := IssueCert(account, device, "phone", false, time.Unix(1, 0))
	if err != nil {
		tb.Fatalf("failed to issue cert: %v", err)
	}
	return cert
}

// TestAccountIDPreservesLegacyGhostID proves the compatibility window: the
// current key can stay the account key and the master device key, so the
// current PeerID becomes the device ID and the current GhostID becomes the
// AccountID without a database migration.
func TestAccountIDPreservesLegacyGhostID(t *testing.T) {
	t.Parallel()

	priv := newTestKey(t)
	peerID := newTestPeerID(t, priv.GetPublic())
	legacy := types.ShortID(types.PeerID(peerID.String()))

	accountID, err := AccountID(priv.GetPublic())
	if err != nil {
		t.Fatalf("AccountID() error = %v", err)
	}
	if accountID != legacy {
		t.Fatalf("AccountID() = %q, want the legacy GhostID %q", accountID, legacy)
	}

	cert := newTestCert(t, priv, priv.GetPublic())
	entry, err := VerifyCert(cert)
	if err != nil {
		t.Fatalf("VerifyCert() error = %v", err)
	}
	if entry.AccountID != legacy {
		t.Fatalf("cert account ID = %q, want %q", entry.AccountID, legacy)
	}
	if entry.DeviceID != types.PeerID(peerID.String()) {
		t.Fatalf("cert device ID = %q, want %q", entry.DeviceID, peerID)
	}
	if !entry.Matches(legacy, priv.GetPublic()) {
		t.Fatal("self-signed master cert does not match its own account")
	}
}

func TestIssueCertAndVerify(t *testing.T) {
	t.Parallel()

	account := newTestKey(t)
	device := newTestKey(t)
	accountID, err := AccountID(account.GetPublic())
	if err != nil {
		t.Fatalf("AccountID() error = %v", err)
	}
	devicePeerID := newTestPeerID(t, device.GetPublic())

	cert := newTestCert(t, account, device.GetPublic())
	entry, err := VerifyCert(cert)
	if err != nil {
		t.Fatalf("VerifyCert() error = %v", err)
	}
	if entry.AccountID != accountID {
		t.Fatalf("cert account ID = %q, want %q", entry.AccountID, accountID)
	}
	if entry.DeviceID != types.PeerID(devicePeerID.String()) {
		t.Fatalf("cert device ID = %q, want %q", entry.DeviceID, devicePeerID)
	}
	if !entry.Matches(accountID, account.GetPublic()) {
		t.Fatal("cert does not match the issuing account")
	}
}

func TestIssueCertCarriesDesktop(t *testing.T) {
	t.Parallel()

	account := newTestKey(t)
	device := newTestKey(t)
	cert, err := IssueCert(account, device.GetPublic(), "desktop", true, time.Unix(1, 0))
	if err != nil {
		t.Fatalf("IssueCert() error = %v", err)
	}
	if _, err := VerifyCert(cert); err != nil {
		t.Fatalf("VerifyCert() error = %v", err)
	}
	if !cert.GetBody().GetDesktop() {
		t.Fatal("certificate lost the desktop flag")
	}
}

func TestVerifyCertRejectsTamperedBody(t *testing.T) {
	t.Parallel()

	account := newTestKey(t)
	device := newTestKey(t)
	cert := newTestCert(t, account, device.GetPublic())

	tampered := proto.Clone(cert).(*protocol.GhostDeviceCert)
	tampered.Body.DeviceName = "tampered"

	if _, err := VerifyCert(tampered); !errors.Is(err, ErrCertSignature) {
		t.Fatalf("VerifyCert() error = %v, want %v", err, ErrCertSignature)
	}
}

func TestVerifyCertRejectsWrongAccountID(t *testing.T) {
	t.Parallel()

	account := newTestKey(t)
	device := newTestKey(t)
	cert := newTestCert(t, account, device.GetPublic())

	tampered := proto.Clone(cert).(*protocol.GhostDeviceCert)
	tampered.Body.AccountId = "wrong-account"

	if _, err := VerifyCert(tampered); !errors.Is(err, ErrCertAccount) {
		t.Fatalf("VerifyCert() error = %v, want %v", err, ErrCertAccount)
	}
}

func TestIssueCertRejectsLongName(t *testing.T) {
	t.Parallel()

	account := newTestKey(t)
	device := newTestKey(t)

	if _, err := IssueCert(account, device.GetPublic(), strings.Repeat("a", MaxDeviceName+1), false, time.Unix(1, 0)); !errors.Is(err, ErrDeviceNameTooLong) {
		t.Fatalf("IssueCert() error = %v, want %v", err, ErrDeviceNameTooLong)
	}
}

func TestVerifyCertRejectsInvalidSignature(t *testing.T) {
	t.Parallel()

	account := newTestKey(t)
	device := newTestKey(t)
	cert := newTestCert(t, account, device.GetPublic())

	tampered := proto.Clone(cert).(*protocol.GhostDeviceCert)
	tampered.Sign[0] ^= 0xff

	if _, err := VerifyCert(tampered); !errors.Is(err, ErrCertSignature) {
		t.Fatalf("VerifyCert(tampered) error = %v, want %v", err, ErrCertSignature)
	}
	if _, err := VerifyCert(cert); err != nil {
		t.Fatalf("VerifyCert(valid) error = %v", err)
	}
}

func TestCertFingerprint(t *testing.T) {
	t.Parallel()

	account := newTestKey(t)
	device := newTestKey(t)
	cert := newTestCert(t, account, device.GetPublic())

	first, err := CertFingerprint(cert)
	if err != nil {
		t.Fatalf("CertFingerprint() error = %v", err)
	}
	second, err := CertFingerprint(proto.Clone(cert).(*protocol.GhostDeviceCert))
	if err != nil {
		t.Fatalf("CertFingerprint(clone) error = %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("CertFingerprint() is not deterministic: %x != %x", first, second)
	}

	changed, err := IssueCert(account, device.GetPublic(), "tablet", false, time.Unix(2, 0))
	if err != nil {
		t.Fatalf("IssueCert() error = %v", err)
	}
	other, err := CertFingerprint(changed)
	if err != nil {
		t.Fatalf("CertFingerprint(changed) error = %v", err)
	}
	if bytes.Equal(first, other) {
		t.Fatal("CertFingerprint() did not change for a different certificate")
	}
	if _, err := CertFingerprint(nil); !errors.Is(err, ErrCertBody) {
		t.Fatalf("CertFingerprint(nil) error = %v, want %v", err, ErrCertBody)
	}
}

func BenchmarkVerifyCert(b *testing.B) {
	account := newTestKey(b)
	device := newTestKey(b)
	cert := newTestCert(b, account, device.GetPublic())

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := VerifyCert(cert); err != nil {
			b.Fatalf("VerifyCert() error = %v", err)
		}
	}
}
