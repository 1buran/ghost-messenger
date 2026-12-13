// Package devicelist builds and broadcasts the account device list.
package devicelist

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// AnnouncePendingKey is set by the one-time device-list announce migration.
const AnnouncePendingKey = "device:list:announce:pending"

var (
	// ErrNoAccountKey reports a secondary trying to issue an account list.
	ErrNoAccountKey = errors.New("account key is unavailable")
	// ErrNoDevices reports an account with no stored device certificate.
	ErrNoDevices = errors.New("account has no stored devices")
	// ErrUnknownDevice reports a revoke target that is not part of this account.
	ErrUnknownDevice = errors.New("device is not part of the account")
)

// Service issues the account device list, queues it for saved contacts and
// wakes the durable outbox.
type Service struct {
	accountKey crypto.PrivKey
	accountID  types.GhostID
	store      Store
	contacts   Contacts
	chat       Chat
	dispatcher Dispatcher
	revoker    Revoker
}

// NewService returns a device-list broadcaster. Only the account master has an
// account key; a secondary must not issue a list.
func NewService(
	accountKey crypto.PrivKey,
	accountID types.GhostID,
	store Store,
	contacts Contacts,
	sender Chat,
	dispatcher Dispatcher,
	revoker Revoker,
) (*Service, error) {
	switch {
	case accountKey == nil:
		return nil, ErrNoAccountKey
	case accountID == "":
		return nil, errors.New("account id is empty")
	case store == nil:
		return nil, errors.New("device store is nil")
	case contacts == nil:
		return nil, errors.New("contacts are nil")
	case sender == nil:
		return nil, errors.New("device list sender is nil")
	case dispatcher == nil:
		return nil, errors.New("device list dispatcher is nil")
	}
	return &Service{
		accountKey: accountKey,
		accountID:  accountID,
		store:      store,
		contacts:   contacts,
		chat:       sender,
		dispatcher: dispatcher,
		revoker:    revoker,
	}, nil
}

// Broadcast queues the current signed device list for every saved contact.
func (s *Service) Broadcast() error {
	return s.broadcast()
}

func (s *Service) broadcast() error {
	payload, version, err := s.payload()
	if err != nil {
		return err
	}

	var errs []error
	queued := 0
	for contact := range s.contacts.All() {
		if err := s.queue(contact.ID, payload); err != nil {
			errs = append(errs, err)
			continue
		}
		queued++
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if err := s.store.SaveDeviceListVersion(s.accountID, version); err != nil {
		return err
	}
	logger.Success("device list broadcast", "contacts", queued, "version", version)
	return nil
}

// Send queues the current signed device list for one contact.
func (s *Service) Send(to types.GhostID) error {
	if to == "" {
		return errors.New("contact id is empty")
	}
	payload, version, err := s.payload()
	if err != nil {
		return err
	}
	if err := s.queue(to, payload); err != nil {
		return err
	}
	if err := s.store.SaveDeviceListVersion(s.accountID, version); err != nil {
		return err
	}
	logger.Success("device list sent", "contact", to, "version", version)
	return nil
}

// Revoke removes a device from the account, broadcasts the authoritative
// device list and queues a durable destroy frame for the target.
func (s *Service) Revoke(target types.PeerID) error {
	if target == "" {
		return ErrUnknownDevice
	}
	cert, ok, err := s.store.LoadDevice(target)
	if err != nil {
		return fmt.Errorf("failed to load revoke target: %w", err)
	}
	if ok {
		body := cert.GetBody()
		if body == nil || body.GetAccountId() != string(s.accountID) {
			return ErrUnknownDevice
		}
	}
	blocked, err := s.store.DeviceBlocked(target)
	if err != nil {
		return fmt.Errorf("failed to load device block: %w", err)
	}
	if !ok && !blocked {
		return ErrUnknownDevice
	}
	var recipients []types.PeerID
	if err := s.store.LoadDevices(func(id types.PeerID, cert *protocol.GhostDeviceCert) bool {
		body := cert.GetBody()
		if body != nil && body.GetAccountId() == string(s.accountID) {
			recipients = append(recipients, id)
		}
		return true
	}); err != nil {
		return fmt.Errorf("failed to load account device peers: %w", err)
	}
	found := slices.Contains(recipients, target)
	if !found {
		recipients = append(recipients, target)
	}
	if err := s.store.BlockDevice(target); err != nil {
		return fmt.Errorf("failed to block device: %w", err)
	}
	if err := s.store.SaveRuntime(AnnouncePendingKey, []byte("pending")); err != nil {
		return fmt.Errorf("failed to mark device list pending: %w", err)
	}
	// Queue destroy while the target is still in the loaded recipient set. A
	// failure here leaves the certificate blocked but present, so the request can
	// be retried without losing the destroy instruction.
	if s.revoker != nil {
		if err := s.revoker.QueueRevoke(target, recipients); err != nil {
			return fmt.Errorf("failed to queue device destroy: %w", err)
		}
	}
	if err := s.store.DeleteDevice(target); err != nil {
		return fmt.Errorf("failed to delete device cert: %w", err)
	}
	if err := s.broadcast(); err != nil {
		return fmt.Errorf("failed to broadcast revoked device list: %w", err)
	}
	if err := s.store.SaveRuntime(AnnouncePendingKey, []byte("done")); err != nil {
		return fmt.Errorf("failed to mark device list done: %w", err)
	}
	logger.Success("device revoked", "device", target)
	return nil
}

func (s *Service) queue(to types.GhostID, payload []byte) error {
	id, err := s.chat.QueueDeviceList(to, payload)
	if err != nil {
		return fmt.Errorf("failed to queue device list for %s: %w", to, err)
	}
	s.dispatcher.Dispatch(messages.MessageQueued{ID: id})
	return nil
}

func (s *Service) payload() ([]byte, uint64, error) {
	devices := make([]*protocol.GhostDeviceCert, 0)
	var blockedErr error
	err := s.store.LoadDevices(func(id types.PeerID, cert *protocol.GhostDeviceCert) bool {
		body := cert.GetBody()
		if body == nil || body.GetAccountId() != string(s.accountID) {
			return true
		}
		blocked, err := s.store.DeviceBlocked(id)
		if err != nil {
			blockedErr = err
			return false
		}
		if blocked {
			return true
		}
		devices = append(devices, cert)
		return true
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to load account devices: %w", err)
	}
	if blockedErr != nil {
		return nil, 0, fmt.Errorf("failed to check account devices: %w", blockedErr)
	}
	if len(devices) == 0 {
		return nil, 0, ErrNoDevices
	}

	sort.Slice(devices, func(i, j int) bool {
		return bytes.Compare(
			devices[i].GetBody().GetDevicePub(),
			devices[j].GetBody().GetDevicePub(),
		) < 0
	})
	version, err := s.store.DeviceListVersion(s.accountID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to load device list version: %w", err)
	}
	now := uint64(time.Now().UnixNano())
	if version < now {
		version = now
	} else {
		version++
	}
	list, err := IssueDeviceList(s.accountKey, devices, version)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to issue device list: %w", err)
	}
	payload, err := proto.Marshal(list)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to marshal device list: %w", err)
	}
	return payload, version, nil
}
