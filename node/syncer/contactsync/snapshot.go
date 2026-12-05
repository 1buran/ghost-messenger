package contactsync

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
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
	states []contacts.State,
	nodes *protocol.GhostNodes,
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
		Id:        uuid.NewString(),
		AccountId: string(accountID),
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
	return nil
}
