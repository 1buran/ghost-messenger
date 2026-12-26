package state

import (
	"errors"
	"fmt"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// DeviceStore is the certificate storage needed by the device registry.
type DeviceStore interface {
	LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error)
	SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error
	DeleteDevice(id types.PeerID) error
	DeviceBlocked(id types.PeerID) (bool, error)
	LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error
	SaveWaitingCert(account types.GhostID, id types.PeerID, cert *protocol.GhostDeviceCert) error
	DeleteWaitingCert(account types.GhostID, id types.PeerID) error
	ListWaitingCerts(
		fn func(account types.GhostID, id types.PeerID, cert *protocol.GhostDeviceCert) bool,
	) error
}

// Devices is a light container for account device certificates.
type Devices struct {
	store DeviceStore
}

// NewDevices returns a device-certificate registry backed by store.
func NewDevices(store DeviceStore) *Devices {
	return &Devices{store: store}
}

// Load returns the stored certificate without verifying it.
func (d *Devices) Load(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	return d.store.LoadDevice(id)
}

// Blocked reports whether the device was permanently revoked.
func (d *Devices) Blocked(id types.PeerID) (bool, error) {
	return d.store.DeviceBlocked(id)
}

// Verified loads a certificate, verifies it and checks that it belongs to id.
func (d *Devices) Verified(id types.PeerID) (identity.Entry, bool, error) {
	blocked, err := d.store.DeviceBlocked(id)
	if err != nil {
		return identity.Entry{}, false, fmt.Errorf("failed to check device block %s: %w", id, err)
	}
	if blocked {
		return identity.Entry{}, false, nil
	}
	cert, ok, err := d.store.LoadDevice(id)
	if err != nil {
		return identity.Entry{}, false, fmt.Errorf("failed to load device certificate %s: %w", id, err)
	}
	if !ok {
		return identity.Entry{}, false, nil
	}
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return identity.Entry{}, false, fmt.Errorf("failed to verify device certificate %s: %w", id, err)
	}
	if entry.DeviceID != id {
		return identity.Entry{}, false, errors.New("device certificate does not match its peer id")
	}
	return entry, true, nil
}

// Save stores a device certificate.
func (d *Devices) Save(id types.PeerID, cert *protocol.GhostDeviceCert) error {
	return d.store.SaveDevice(id, cert)
}

// Delete removes a device certificate.
func (d *Devices) Delete(id types.PeerID) error {
	return d.store.DeleteDevice(id)
}

// Each iterates over the stored device certificates.
func (d *Devices) Each(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error {
	return d.store.LoadDevices(fn)
}

// SaveWaitingCert stores a contact device certificate until its contact state
// is known.
func (d *Devices) SaveWaitingCert(
	account types.GhostID,
	id types.PeerID,
	cert *protocol.GhostDeviceCert,
) error {
	return d.store.SaveWaitingCert(account, id, cert)
}

// DeleteWaitingCert removes a stored waiting contact device certificate.
func (d *Devices) DeleteWaitingCert(account types.GhostID, id types.PeerID) error {
	return d.store.DeleteWaitingCert(account, id)
}

// ListWaitingCerts iterates over waiting contact device certificates.
func (d *Devices) ListWaitingCerts(
	fn func(account types.GhostID, id types.PeerID, cert *protocol.GhostDeviceCert) bool,
) error {
	return d.store.ListWaitingCerts(fn)
}
