// Package syncer contains the account state synchronization services.
package syncer

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/google/uuid"
	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// contactsSnapshotDomain separates the account contact snapshot signature
	// from any other use of the account key. The trailing NUL makes the
	// context self-delimiting.
	contactsSnapshotDomain = "ghost/contact-snapshot/v1\x00"

	// maxContacts bounds one contact snapshot. Every contact costs a node,
	// an account key and its tags on the wire.
	maxContacts = 4096
	// maxAliasLength bounds a contact alias in one snapshot.
	maxAliasLength = 256
	// maxTagLength bounds one contact tag in one snapshot.
	maxTagLength = 64
	// maxTags bounds the tags of one contact in one snapshot.
	maxTags = 256
)

var (
	// ErrContactsSnapshot is reported for an invalid or tampered contact snapshot.
	ErrContactsSnapshot = errors.New("invalid contact snapshot")
)

// IssueContactsSnapshot converts contact records into an account-key-signed snapshot.
func IssueContactsSnapshot(
	accountKey crypto.PrivKey,
	accountID types.GhostID,
	records []contacts.Record,
	version uint64,
) (*protocol.GhostContactSnapshot, error) {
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
	if version == 0 {
		return nil, errors.New("contact snapshot version is missing")
	}
	if len(records) > maxContacts {
		return nil, fmt.Errorf("contact snapshot has %d contacts, maximum is %d", len(records), maxContacts)
	}

	snapshot := &protocol.GhostContactSnapshot{
		AccountId: string(accountID),
		Version:   version,
		Contacts:  make([]*protocol.GhostContact, 0, len(records)),
		Id:        uuid.NewString(),
	}
	seen := make(map[types.GhostID]struct{}, len(records))
	for _, record := range records {
		if err := ValidateContactRecord(record); err != nil {
			return nil, err
		}
		if _, ok := seen[record.ID]; ok {
			return nil, fmt.Errorf("contact %s is duplicated", record.ID)
		}
		seen[record.ID] = struct{}{}
		snapshot.Contacts = append(snapshot.Contacts, &protocol.GhostContact{
			Id:         string(record.ID),
			Alias:      record.Alias,
			Node:       string(record.Node),
			AccountPub: record.AccountPub,
			Bot:        record.Bot,
			Tags:       record.Tags,
		})
	}
	slices.SortFunc(snapshot.GetContacts(), func(a, b *protocol.GhostContact) int {
		return cmp.Compare(a.GetId(), b.GetId())
	})

	payload, err := contactsSnapshotPayload(snapshot)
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

// VerifyContactsSnapshot checks the account signature and every contact record in the
// snapshot. It returns the records ready for contacts.ApplySnapshot.
func VerifyContactsSnapshot(
	snapshot *protocol.GhostContactSnapshot,
	accountPub crypto.PubKey,
) ([]contacts.Record, error) {
	if snapshot == nil {
		return nil, fmt.Errorf("%w: snapshot is missing", ErrContactsSnapshot)
	}
	if accountPub == nil {
		return nil, errors.New("account public key is nil")
	}
	if snapshot.GetVersion() == 0 {
		return nil, fmt.Errorf("%w: version is missing", ErrContactsSnapshot)
	}
	if !domain.IsUUID(snapshot.GetId()) {
		return nil, fmt.Errorf("%w: snapshot id is invalid", ErrContactsSnapshot)
	}
	if len(snapshot.GetContacts()) > maxContacts {
		return nil, fmt.Errorf("%w: too many contacts", ErrContactsSnapshot)
	}

	payload, err := contactsSnapshotPayload(snapshot)
	if err != nil {
		return nil, err
	}
	ok, err := accountPub.Verify(payload, snapshot.GetSign())
	if err != nil || !ok {
		return nil, fmt.Errorf("%w: account signature verification failed", ErrContactsSnapshot)
	}

	accountID, err := identity.AccountID(accountPub)
	if err != nil {
		return nil, fmt.Errorf("failed to derive snapshot account id: %w", err)
	}
	if snapshot.GetAccountId() != string(accountID) {
		return nil, fmt.Errorf("%w: account id does not match the signing key", ErrContactsSnapshot)
	}

	records := make([]contacts.Record, 0, len(snapshot.GetContacts()))
	seen := make(map[types.GhostID]struct{}, len(snapshot.GetContacts()))
	for _, contact := range snapshot.GetContacts() {
		if contact == nil {
			return nil, fmt.Errorf("%w: contact is nil", ErrContactsSnapshot)
		}
		record := contacts.Record{
			ID:         types.GhostID(contact.GetId()),
			Alias:      contact.GetAlias(),
			Node:       types.PeerID(contact.GetNode()),
			AccountPub: contact.GetAccountPub(),
			Bot:        contact.GetBot(),
			Tags:       contact.GetTags(),
		}
		if err := ValidateContactRecord(record); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrContactsSnapshot, err)
		}
		if _, ok := seen[record.ID]; ok {
			return nil, fmt.Errorf("%w: contact %s is duplicated", ErrContactsSnapshot, record.ID)
		}
		seen[record.ID] = struct{}{}
		records = append(records, record)
	}
	return records, nil
}

// ValidateContactRecord checks the fields that must stay bound together in a contact
// snapshot: the account ID, node and pinned account key.
func ValidateContactRecord(record contacts.Record) error {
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

// contactsSnapshotPayload returns the canonical bytes signed by the account key.
func contactsSnapshotPayload(snapshot *protocol.GhostContactSnapshot) ([]byte, error) {
	body := &protocol.GhostContactSnapshot{
		AccountId: snapshot.GetAccountId(),
		Version:   snapshot.GetVersion(),
		Contacts:  snapshot.GetContacts(),
		Id:        snapshot.GetId(),
	}
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal contact snapshot: %w", err)
	}
	payload := make([]byte, 0, len(contactsSnapshotDomain)+len(raw))
	payload = append(payload, contactsSnapshotDomain...)
	payload = append(payload, raw...)
	return payload, nil
}
