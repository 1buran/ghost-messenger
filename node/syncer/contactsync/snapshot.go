package contactsync

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

var (
	// ErrInvalidSnapshot is reported for an invalid or tampered snapshot.
	ErrInvalidSnapshot = errors.New("invalid contact snapshot")
)

// IssueSnapshot converts replicated states and account nodes into an
// account-signed bootstrap snapshot.
func IssueSnapshot(
	accountKey crypto.PrivKey,
	accountID types.GhostID,
	alias string,
	states []contacts.State,
	nodes *protocol.GhostNodes,
	contactDeviceCerts []*protocol.GhostDeviceCert,
) (*protocol.GhostContactsSnapshot, error) {
	if accountKey == nil {
		return nil, errors.New("account key is nil")
	}
	if accountID == "" {
		return nil, errors.New("account id is empty")
	}
	derivedID, err := identity.AccountID(accountKey.GetPublic())
	if err != nil {
		return nil, fmt.Errorf("failed to derive account id: %w", err)
	}
	if derivedID != accountID {
		return nil, errors.New("account key does not match the account id")
	}
	if len(states) > maxContacts {
		return nil, fmt.Errorf("contact snapshot has %d contacts, maximum is %d", len(states), maxContacts)
	}

	snapshot := &protocol.GhostContactsSnapshot{
		Id:        protocol.NewMessageID(),
		AccountId: string(accountID),
		Alias:     alias,
		Nodes:     nodes,
		Contacts:  make([]*protocol.GhostContact, 0, len(states)),
	}
	seen := make(map[types.GhostID]struct{}, len(states))
	for _, state := range states {
		if err := ValidateState(state); err != nil {
			return nil, err
		}
		if _, ok := seen[state.Record.ID]; ok {
			return nil, fmt.Errorf("contact %s is duplicated", state.Record.ID)
		}
		seen[state.Record.ID] = struct{}{}
		snapshot.Contacts = append(snapshot.Contacts, contactToProto(state))
	}
	slices.SortFunc(snapshot.GetContacts(), func(a, b *protocol.GhostContact) int {
		return strings.Compare(a.GetId(), b.GetId())
	})
	devices, err := validateContactDeviceCerts(states, contactDeviceCerts)
	if err != nil {
		return nil, err
	}
	snapshot.ContactDeviceCerts = devices

	payload, err := snapshotPayload(snapshot)
	if err != nil {
		return nil, err
	}
	sign, err := accountKey.Sign(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to sign contact snapshot: %w", err)
	}
	snapshot.Sign = sign
	return snapshot, nil
}

// VerifySnapshot checks the account signature, every contact state and the
// master-owned account nodes.
func VerifySnapshot(snapshot *protocol.GhostContactsSnapshot, accountPub crypto.PubKey) error {
	if snapshot == nil {
		return fmt.Errorf("%w: snapshot is missing", ErrInvalidSnapshot)
	}
	if accountPub == nil {
		return errors.New("account public key is nil")
	}
	if !domain.IsUUID(snapshot.GetId()) {
		return fmt.Errorf("%w: snapshot id is invalid", ErrInvalidSnapshot)
	}
	if len(snapshot.GetContacts()) > maxContacts {
		return fmt.Errorf("%w: too many contacts", ErrInvalidSnapshot)
	}

	payload, err := snapshotPayload(snapshot)
	if err != nil {
		return err
	}
	ok, err := accountPub.Verify(payload, snapshot.GetSign())
	if err != nil || !ok {
		return fmt.Errorf("%w: account signature verification failed", ErrInvalidSnapshot)
	}

	accountID, err := identity.AccountID(accountPub)
	if err != nil {
		return fmt.Errorf("failed to derive snapshot account id: %w", err)
	}
	if snapshot.GetAccountId() != string(accountID) {
		return fmt.Errorf("%w: account id does not match the signing key", ErrInvalidSnapshot)
	}
	if err := verifyNodes(snapshot.GetNodes(), accountPub); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidSnapshot, err)
	}

	seen := make(map[types.GhostID]struct{}, len(snapshot.GetContacts()))
	states := make([]contacts.State, 0, len(snapshot.GetContacts()))
	for _, contact := range snapshot.GetContacts() {
		if contact == nil {
			return fmt.Errorf("%w: contact is nil", ErrInvalidSnapshot)
		}
		state, err := contactStateFromProto(contact)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidSnapshot, err)
		}
		if err := ValidateState(state); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidSnapshot, err)
		}
		if _, ok := seen[state.Record.ID]; ok {
			return fmt.Errorf("%w: contact %s is duplicated", ErrInvalidSnapshot, state.Record.ID)
		}
		seen[state.Record.ID] = struct{}{}
		states = append(states, state)
	}
	if _, err := validateContactDeviceCerts(states, snapshot.GetContactDeviceCerts()); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidSnapshot, err)
	}
	return nil
}

func validateContactDeviceCerts(
	states []contacts.State,
	certs []*protocol.GhostDeviceCert,
) ([]*protocol.GhostDeviceCert, error) {
	if len(certs) > maxContactDeviceCerts {
		return nil, fmt.Errorf("contact snapshot has %d device certificates, maximum is %d", len(certs), maxContactDeviceCerts)
	}
	records := make(map[types.GhostID]contacts.Record, len(states))
	for _, state := range states {
		if state.Operation == contacts.OperationUpdate {
			records[state.Record.ID] = state.Record
		}
	}
	seen := make(map[types.PeerID]struct{}, len(certs))
	out := make([]*protocol.GhostDeviceCert, 0, len(certs))
	for _, cert := range certs {
		entry, err := identity.VerifyCert(cert)
		if err != nil {
			return nil, fmt.Errorf("contact device certificate is invalid: %w", err)
		}
		record, ok := records[entry.AccountID]
		if !ok {
			return nil, fmt.Errorf("contact device certificate belongs to unknown contact %s", entry.AccountID)
		}
		accountPub, err := crypto.MarshalPublicKey(entry.AccountPub)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal contact account key: %w", err)
		}
		if !bytes.Equal(accountPub, record.AccountPub) {
			return nil, fmt.Errorf("contact device certificate account key does not match %s", entry.AccountID)
		}
		if _, ok := seen[entry.DeviceID]; ok {
			return nil, fmt.Errorf("contact device certificate %s is duplicated", entry.DeviceID)
		}
		seen[entry.DeviceID] = struct{}{}
		out = append(out, proto.Clone(cert).(*protocol.GhostDeviceCert))
	}
	slices.SortFunc(out, func(a, b *protocol.GhostDeviceCert) int {
		if cmp := strings.Compare(a.GetBody().GetAccountId(), b.GetBody().GetAccountId()); cmp != 0 {
			return cmp
		}
		return bytes.Compare(a.GetBody().GetDevicePub(), b.GetBody().GetDevicePub())
	})
	return out, nil
}

// contactDeviceCerts returns cached certificates of the snapshot contacts. Only
// certificates whose account key matches the pinned contact key are included.
func (s *Syncer) contactDeviceCerts(states []contacts.State) []*protocol.GhostDeviceCert {
	records := make(map[types.GhostID][]byte, len(states))
	for _, state := range states {
		if state.Operation == contacts.OperationUpdate {
			records[state.Record.ID] = state.Record.AccountPub
		}
	}
	devices := make([]*protocol.GhostDeviceCert, 0)
	if s.devices == nil {
		return devices
	}
	_ = s.devices.Each(func(_ types.PeerID, cert *protocol.GhostDeviceCert) bool {
		entry, err := identity.VerifyCert(cert)
		if err != nil {
			return true
		}
		accountPub, ok := records[entry.AccountID]
		if !ok {
			return true
		}
		pub, err := crypto.MarshalPublicKey(entry.AccountPub)
		if err != nil || !bytes.Equal(pub, accountPub) {
			return true
		}
		devices = append(devices, proto.Clone(cert).(*protocol.GhostDeviceCert))
		return true
	})
	return devices
}

// saveContactDeviceCerts stores certificates supplied by a verified snapshot. The
// account key bindings were already checked by VerifySnapshot.
func (s *Syncer) saveContactDeviceCerts(
	states []contacts.State,
	certs []*protocol.GhostDeviceCert,
) error {
	if s.devices == nil || len(certs) == 0 {
		return nil
	}
	records := make(map[types.GhostID][]byte, len(states))
	for _, state := range states {
		if state.Operation == contacts.OperationUpdate {
			records[state.Record.ID] = state.Record.AccountPub
		}
	}
	for _, cert := range certs {
		entry, err := identity.VerifyCert(cert)
		if err != nil {
			return err
		}
		accountPub, ok := records[entry.AccountID]
		if !ok {
			return fmt.Errorf("contact device certificate belongs to unknown contact %s", entry.AccountID)
		}
		pub, err := crypto.MarshalPublicKey(entry.AccountPub)
		if err != nil {
			return err
		}
		if !bytes.Equal(pub, accountPub) {
			return fmt.Errorf("contact device certificate account key does not match %s", entry.AccountID)
		}
		if err := s.devices.Save(entry.DeviceID, proto.Clone(cert).(*protocol.GhostDeviceCert)); err != nil {
			return fmt.Errorf("failed to save contact device %s: %w", entry.DeviceID, err)
		}
	}
	return nil
}

// ValidateState checks one replicated contact state.
func ValidateState(state contacts.State) error {
	if state.Record.ID == "" {
		return errors.New("contact id is empty")
	}
	if state.UpdatedAt == 0 {
		return fmt.Errorf("contact %s has no update timestamp", state.Record.ID)
	}
	switch state.Operation {
	case contacts.OperationDelete:
		return nil
	case contacts.OperationUpdate:
		return ValidateRecord(state.Record)
	default:
		return fmt.Errorf("contact %s has an invalid operation", state.Record.ID)
	}
}

// ValidateRecord checks the fields that must stay bound together in a contact
// state: the account ID, node and pinned account key.
func ValidateRecord(record contacts.Record) error {
	if record.ID == "" {
		return errors.New("contact id is empty")
	}
	if record.Node == "" {
		return fmt.Errorf("contact %s has no node", record.ID)
	}
	if _, err := record.Node.Decode(); err != nil {
		return fmt.Errorf("contact %s node is invalid: %w", record.ID, err)
	}
	if len(record.AccountPub) == 0 {
		return fmt.Errorf("contact %s has no account key", record.ID)
	}
	pub, err := crypto.UnmarshalPublicKey(record.AccountPub)
	if err != nil {
		return fmt.Errorf("contact %s account key is invalid: %w", record.ID, err)
	}
	accountID, err := identity.AccountID(pub)
	if err != nil {
		return fmt.Errorf("contact %s account id is invalid: %w", record.ID, err)
	}
	if accountID != record.ID {
		return fmt.Errorf("contact %s account key belongs to %s", record.ID, accountID)
	}
	if len(record.Alias) > maxAliasLength {
		return fmt.Errorf("contact %s alias is too long", record.ID)
	}
	if len(record.Tags) > maxTags {
		return fmt.Errorf("contact %s has too many tags", record.ID)
	}
	seen := make(map[string]struct{}, len(record.Tags))
	for _, tag := range record.Tags {
		if tag == "" {
			return fmt.Errorf("contact %s has an empty tag", record.ID)
		}
		if len(tag) > maxTagLength {
			return fmt.Errorf("contact %s tag %q is too long", record.ID, tag)
		}
		if _, ok := seen[tag]; ok {
			return fmt.Errorf("contact %s tag %q is duplicated", record.ID, tag)
		}
		seen[tag] = struct{}{}
	}
	if len(record.Spec) > 0 {
		if !domain.IsBase64(string(record.Spec)) {
			return fmt.Errorf("contact %s bot spec is invalid", record.ID)
		}
		decoded, err := base64.StdEncoding.DecodeString(string(record.Spec))
		if err != nil || !domain.IsSpec(decoded) {
			return fmt.Errorf("contact %s bot spec is invalid", record.ID)
		}
	}
	return nil
}
