// Package devicelist builds and broadcasts the account device list.
package devicelist

import (
	"bytes"
	"errors"
	"fmt"
	"iter"
	"sort"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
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
)

// Store lists the stored device certificates.
type Store interface {
	LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error
}

// Contacts enumerates saved contacts.
type Contacts interface {
	All() iter.Seq[contacts.Contact]
}

// Chat stores a control message in the durable outgoing queue.
type Chat interface {
	QueueDeviceList(to types.GhostID, payload []byte) (string, error)
}

// Dispatcher wakes the outbox worker after a control message is stored.
type Dispatcher interface {
	Dispatch(msg core.Msg)
}

// Service issues the account device list, queues it for saved contacts and
// wakes the durable outbox.
type Service struct {
	accountKey crypto.PrivKey
	accountID  types.GhostID
	store      Store
	contacts   Contacts
	chat       Chat
	dispatcher Dispatcher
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
	}, nil
}

// Broadcast queues the current signed device list for every saved contact.
func (s *Service) Broadcast() error {
	payload, err := s.payload()
	if err != nil {
		return err
	}

	var errs []error
	for contact := range s.contacts.All() {
		if err := s.queue(contact.ID, payload); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Send queues the current signed device list for one contact.
func (s *Service) Send(to types.GhostID) error {
	if to == "" {
		return errors.New("contact id is empty")
	}
	payload, err := s.payload()
	if err != nil {
		return err
	}
	return s.queue(to, payload)
}

// queue stores the list in the durable outbox and wakes its worker.
func (s *Service) queue(to types.GhostID, payload []byte) error {
	id, err := s.chat.QueueDeviceList(to, payload)
	if err != nil {
		return fmt.Errorf("failed to queue device list for %s: %w", to, err)
	}
	s.dispatcher.Dispatch(messages.MessageQueued{ID: id})
	return nil
}

func (s *Service) payload() ([]byte, error) {
	devices := make([]*protocol.GhostDeviceCert, 0)
	err := s.store.LoadDevices(func(_ types.PeerID, cert *protocol.GhostDeviceCert) bool {
		body := cert.GetBody()
		if body == nil || body.GetAccountId() != string(s.accountID) {
			return true
		}
		devices = append(devices, cert)
		return true
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load account devices: %w", err)
	}
	if len(devices) == 0 {
		return nil, ErrNoDevices
	}

	sort.Slice(devices, func(i, j int) bool {
		return bytes.Compare(
			devices[i].GetBody().GetDevicePub(),
			devices[j].GetBody().GetDevicePub(),
		) < 0
	})
	version := uint64(time.Now().UnixNano())
	list, err := IssueDeviceList(s.accountKey, devices, version)
	if err != nil {
		return nil, fmt.Errorf("failed to issue device list: %w", err)
	}
	payload, err := proto.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal device list: %w", err)
	}
	return payload, nil
}
