package identity

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/protocol"
)

const (
	// certDomain separates device-certificate signatures from any other use of
	// the account key. The trailing NUL makes the context self-delimiting.
	certDomain = "ghost/device-cert/v1\x00"
	// MaxDeviceName is the maximum byte length of a device name in a certificate.
	MaxDeviceName = 64
)

// certPayload returns the canonical bytes signed by the account key.
func certPayload(body *protocol.GhostDevice) ([]byte, error) {
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal device cert body: %w", err)
	}
	payload := make([]byte, 0, len(certDomain)+len(raw))
	payload = append(payload, certDomain...)
	payload = append(payload, raw...)
	return payload, nil
}

// CertFingerprint returns the SHA-256 digest of the canonical certificate
// bytes. It changes whenever the signed body or its signature changes.
func CertFingerprint(cert *protocol.GhostDeviceCert) ([]byte, error) {
	if cert == nil || cert.GetBody() == nil {
		return nil, ErrCertBody
	}
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(cert)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal device cert: %w", err)
	}
	sum := sha256.Sum256(raw)
	return sum[:], nil
}

// IssueCert returns a device certificate signed by the account key. The device
// key stays on its device; the account key stays on the master. desktop marks
// the web and desktop clients; mobile clients pass false.
func IssueCert(account crypto.PrivKey, device crypto.PubKey, name string, desktop bool, now time.Time) (*protocol.GhostDeviceCert, error) {
	if account == nil {
		return nil, errors.New("account key is nil")
	}
	if device == nil {
		return nil, errors.New("device key is nil")
	}
	if len(name) > MaxDeviceName {
		return nil, ErrDeviceNameTooLong
	}

	accountID, err := AccountID(account.GetPublic())
	if err != nil {
		return nil, err
	}
	accountPub, err := crypto.MarshalPublicKey(account.GetPublic())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal account key: %w", err)
	}
	devicePub, err := crypto.MarshalPublicKey(device)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal device key: %w", err)
	}

	body := &protocol.GhostDevice{
		AccountId:  string(accountID),
		AccountPub: accountPub,
		DevicePub:  devicePub,
		DeviceName: name,
		IssuedAt:   now.Unix(),
		Desktop:    desktop,
	}
	payload, err := certPayload(body)
	if err != nil {
		return nil, err
	}
	sign, err := account.Sign(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to sign device cert: %w", err)
	}

	return &protocol.GhostDeviceCert{Body: body, Sign: sign}, nil
}

// VerifyCert verifies a device certificate and returns its verified entry. It
// does not check the caller's pinned account key; the device session does that.
func VerifyCert(cert *protocol.GhostDeviceCert) (Entry, error) {
	if cert == nil || cert.GetBody() == nil {
		return Entry{}, ErrCertBody
	}

	body := cert.GetBody()

	accountPub, err := crypto.UnmarshalPublicKey(body.GetAccountPub())
	if err != nil {
		return Entry{}, fmt.Errorf("failed to unmarshal account key: %w", err)
	}
	devicePub, err := crypto.UnmarshalPublicKey(body.GetDevicePub())
	if err != nil {
		return Entry{}, fmt.Errorf("failed to unmarshal device key: %w", err)
	}

	accountID, err := AccountID(accountPub)
	if err != nil {
		return Entry{}, err
	}
	if string(accountID) != body.GetAccountId() {
		return Entry{}, ErrCertAccount
	}

	payload, err := certPayload(body)
	if err != nil {
		return Entry{}, err
	}
	ok, err := accountPub.Verify(payload, cert.GetSign())
	if err != nil {
		return Entry{}, errors.Join(ErrCertSignature, err)
	}
	if !ok {
		return Entry{}, ErrCertSignature
	}
	if len(body.GetDeviceName()) > MaxDeviceName {
		return Entry{}, ErrDeviceNameTooLong
	}

	deviceID, err := DevicePeerID(devicePub)
	if err != nil {
		return Entry{}, err
	}
	return Entry{
		AccountID:  accountID,
		AccountPub: accountPub,
		DeviceID:   deviceID,
		DevicePub:  devicePub,
		Cert:       proto.Clone(cert).(*protocol.GhostDeviceCert),
	}, nil
}
