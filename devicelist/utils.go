package devicelist

import (
	"bytes"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// deviceListDomain separates the account device list signature from any
	// other use of the account key. The trailing NUL makes the context
	// self-delimiting.
	deviceListDomain = "ghost/device-list/v1\x00"
	// MaxDeviceList bounds one account device list; every device costs two
	// public keys and a signature on the wire.
	MaxDeviceList = 64
)

var (
	// ErrDeviceListVersion reports a missing or zero device list version.
	ErrDeviceListVersion = errors.New("device list version is missing")
	// ErrDeviceListSize reports an empty or oversized device list.
	ErrDeviceListSize = errors.New("device list size is invalid")
	// ErrDeviceListSignature reports an invalid account-key signature over a device list.
	ErrDeviceListSignature = errors.New("device list signature verification failed")
	// ErrDeviceListAccount reports a device certificate issued by another account.
	ErrDeviceListAccount = errors.New("device list contains another account")
	// ErrDeviceListDuplicate reports the same device repeated in one list.
	ErrDeviceListDuplicate = errors.New("device list contains a duplicate device")
)

// deviceListPayload returns the canonical bytes signed by the account key.
func deviceListPayload(list *protocol.GhostDeviceList) ([]byte, error) {
	body := &protocol.GhostDeviceList{
		Version: list.GetVersion(),
		Devices: list.GetDevices(),
	}
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal device list: %w", err)
	}
	payload := make([]byte, 0, len(deviceListDomain)+len(raw))
	payload = append(payload, deviceListDomain...)
	payload = append(payload, raw...)
	return payload, nil
}

// IssueDeviceList returns the account-signed list of devices. Every certificate
// must belong to account; a list with another account or a duplicate device is
// rejected before signing.
func IssueDeviceList(
	account crypto.PrivKey,
	devices []*protocol.GhostDeviceCert,
	version uint64,
) (*protocol.GhostDeviceList, error) {
	if account == nil {
		return nil, errors.New("account key is nil")
	}
	if version == 0 {
		return nil, ErrDeviceListVersion
	}
	if len(devices) == 0 || len(devices) > MaxDeviceList {
		return nil, ErrDeviceListSize
	}

	accountID, err := identity.AccountID(account.GetPublic())
	if err != nil {
		return nil, err
	}
	accountPub, err := crypto.MarshalPublicKey(account.GetPublic())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal account key: %w", err)
	}

	seen := make(map[types.PeerID]struct{}, len(devices))
	cloned := make([]*protocol.GhostDeviceCert, 0, len(devices))
	for _, cert := range devices {
		entry, err := identity.VerifyCert(cert)
		if err != nil {
			return nil, fmt.Errorf("invalid device cert in list: %w", err)
		}
		certPub, err := crypto.MarshalPublicKey(entry.AccountPub)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal a device account key: %w", err)
		}
		if entry.AccountID != accountID || !bytes.Equal(certPub, accountPub) {
			return nil, ErrDeviceListAccount
		}
		if _, ok := seen[entry.DeviceID]; ok {
			return nil, ErrDeviceListDuplicate
		}
		seen[entry.DeviceID] = struct{}{}
		cloned = append(cloned, entry.Cert)
	}

	list := &protocol.GhostDeviceList{Version: version, Devices: cloned}
	payload, err := deviceListPayload(list)
	if err != nil {
		return nil, err
	}
	sign, err := account.Sign(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to sign device list: %w", err)
	}
	list.Sign = sign
	return list, nil
}

// VerifyDeviceList checks the account signature and every device certificate in
// the list, and returns the verified entries in list order.
func VerifyDeviceList(list *protocol.GhostDeviceList, accountPub crypto.PubKey) ([]identity.Entry, error) {
	if list == nil {
		return nil, errors.New("device list is nil")
	}
	if list.GetVersion() == 0 {
		return nil, ErrDeviceListVersion
	}
	if len(list.GetDevices()) == 0 || len(list.GetDevices()) > MaxDeviceList {
		return nil, ErrDeviceListSize
	}
	if accountPub == nil {
		return nil, errors.New("account public key is nil")
	}

	payload, err := deviceListPayload(list)
	if err != nil {
		return nil, err
	}
	ok, err := accountPub.Verify(payload, list.GetSign())
	if err != nil {
		return nil, errors.Join(ErrDeviceListSignature, err)
	}
	if !ok {
		return nil, ErrDeviceListSignature
	}

	accountID, err := identity.AccountID(accountPub)
	if err != nil {
		return nil, err
	}
	pinnedPub, err := crypto.MarshalPublicKey(accountPub)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal account key: %w", err)
	}

	seen := make(map[types.PeerID]struct{}, len(list.GetDevices()))
	entries := make([]identity.Entry, 0, len(list.GetDevices()))
	for _, cert := range list.GetDevices() {
		entry, err := identity.VerifyCert(cert)
		if err != nil {
			return nil, fmt.Errorf("invalid device cert in list: %w", err)
		}
		certPub, err := crypto.MarshalPublicKey(entry.AccountPub)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal a device account key: %w", err)
		}
		if entry.AccountID != accountID || !bytes.Equal(certPub, pinnedPub) {
			return nil, ErrDeviceListAccount
		}
		if _, ok := seen[entry.DeviceID]; ok {
			return nil, ErrDeviceListDuplicate
		}
		seen[entry.DeviceID] = struct{}{}
		entries = append(entries, entry)
	}
	return entries, nil
}
