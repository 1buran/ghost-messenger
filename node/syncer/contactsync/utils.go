package contactsync

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	// contactSyncDomain separates contact frame signatures from other uses of a
	// device key. The trailing NUL makes the context self-delimiting.
	contactSyncDomain = "ghost/contact-sync/v1\x00"
	// snapshotDomain separates account-signed bootstrap snapshots.
	snapshotDomain = "ghost/contact-snapshot/v2\x00"
	// pairContactsDomain separates device-signed post-pairing contacts frames.
	pairContactsDomain = "ghost/pair-contacts/v1\x00"
	// nodesDomain separates account-signed node-list updates.
	nodesDomain = "ghost/nodes/v1\x00"

	// maxContacts bounds one snapshot.
	maxContacts = 4096
	// maxAliasLength bounds a contact alias.
	maxAliasLength = 256
	// maxTagLength bounds one contact tag.
	maxTagLength = 64
	// maxTags bounds the tags of one contact.
	maxTags = 256
	// maxContactDeviceCerts bounds cached contact device certificates.
	maxContactDeviceCerts = 4096
)

func statesFromSnapshot(snapshot *protocol.GhostContactsSnapshot) ([]contacts.State, error) {
	states := make([]contacts.State, 0, len(snapshot.GetContacts()))
	for _, contact := range snapshot.GetContacts() {
		state, err := contactStateFromProto(contact)
		if err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, nil
}

func contactToProto(state contacts.State) *protocol.GhostContact {
	operation := protocol.GhostContact_UPDATE
	if state.Deleted() {
		operation = protocol.GhostContact_DELETE
	}
	contact := &protocol.GhostContact{
		Id:         string(state.Record.ID),
		Alias:      state.Record.Alias,
		Node:       string(state.Record.Node),
		AccountPub: slices.Clone(state.Record.AccountPub),
		Bot:        state.Record.Bot,
		Tags:       sortedTags(state.Record.Tags),
		Spec:       slices.Clone(state.Record.Spec),
		Operation:  operation,
		UpdatedAt:  state.UpdatedAt,
	}
	return contact
}

func contactStateFromProto(contact *protocol.GhostContact) (contacts.State, error) {
	if contact == nil {
		return contacts.State{}, errors.New("contact is nil")
	}
	operation := contacts.OperationUpdate
	switch contact.GetOperation() {
	case protocol.GhostContact_UPDATE:
	case protocol.GhostContact_DELETE:
		operation = contacts.OperationDelete
	default:
		return contacts.State{}, errors.New("contact operation is invalid")
	}
	return contacts.State{
		Record: contacts.Record{
			ID:         types.GhostID(contact.GetId()),
			Alias:      contact.GetAlias(),
			Node:       types.PeerID(contact.GetNode()),
			AccountPub: slices.Clone(contact.GetAccountPub()),
			Bot:        contact.GetBot(),
			Tags:       sortedTags(contact.GetTags()),
			Spec:       slices.Clone(contact.GetSpec()),
		},
		Operation: operation,
		UpdatedAt: contact.GetUpdatedAt(),
	}, nil
}

func snapshotPayload(snapshot *protocol.GhostContactsSnapshot) ([]byte, error) {
	body := proto.Clone(snapshot).(*protocol.GhostContactsSnapshot)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal contact snapshot: %w", err)
	}
	return append([]byte(snapshotDomain), raw...), nil
}

func verifyNodes(nodes *protocol.GhostNodes, accountPub crypto.PubKey) error {
	if nodes == nil {
		return nil
	}
	if nodes.GetVersion() == 0 && len(nodes.GetNodes()) == 0 {
		return nil
	}
	if nodes.GetVersion() == 0 {
		return errors.New("nodes version is missing")
	}
	seen := make(map[types.PeerID]struct{}, len(nodes.GetNodes()))
	for _, node := range nodes.GetNodes() {
		if node == nil || node.GetPeerId() == "" || node.GetCert() == nil {
			return errors.New("account node is incomplete")
		}
		entry, err := identity.VerifyCert(node.GetCert())
		if err != nil {
			return fmt.Errorf("account node cert is invalid: %w", err)
		}
		if entry.DeviceID != types.PeerID(node.GetPeerId()) {
			return errors.New("account node id does not match its certificate")
		}
		accountID, err := identity.AccountID(accountPub)
		if err != nil || entry.AccountID != accountID {
			return errors.New("account node belongs to another account")
		}
		if _, ok := seen[entry.DeviceID]; ok {
			return fmt.Errorf("account node %s is duplicated", entry.DeviceID)
		}
		seen[entry.DeviceID] = struct{}{}
	}
	return nil
}

func signContactFrame(frame *protocol.GhostContactSync, key crypto.PrivKey) (*protocol.GhostContactSync, error) {
	if key == nil {
		return nil, errors.New("contact frame signing key is nil")
	}
	body := proto.Clone(frame).(*protocol.GhostContactSync)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal contact sync frame: %w", err)
	}
	sign, err := key.Sign(append([]byte(contactSyncDomain), raw...))
	if err != nil {
		return nil, fmt.Errorf("failed to sign contact sync frame: %w", err)
	}
	body.Sign = sign
	return body, nil
}

func verifyContactFrame(frame *protocol.GhostContactSync, pub crypto.PubKey) error {
	body := proto.Clone(frame).(*protocol.GhostContactSync)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to marshal contact sync frame: %w", err)
	}
	ok, err := pub.Verify(append([]byte(contactSyncDomain), raw...), frame.GetSign())
	if err != nil || !ok {
		return errors.New("contact sync frame signature verification failed")
	}
	return nil
}

func signPairContactsFrame(frame *protocol.GhostPairContacts, key crypto.PrivKey) (*protocol.GhostPairContacts, error) {
	if key == nil {
		return nil, errors.New("snapshot frame signing key is nil")
	}
	body := proto.Clone(frame).(*protocol.GhostPairContacts)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal snapshot sync frame: %w", err)
	}
	sign, err := key.Sign(append([]byte(pairContactsDomain), raw...))
	if err != nil {
		return nil, fmt.Errorf("failed to sign snapshot sync frame: %w", err)
	}
	body.Sign = sign
	return body, nil
}

func verifyPairContactsFrame(frame *protocol.GhostPairContacts, pub crypto.PubKey) error {
	body := proto.Clone(frame).(*protocol.GhostPairContacts)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to marshal snapshot sync frame: %w", err)
	}
	ok, err := pub.Verify(append([]byte(pairContactsDomain), raw...), frame.GetSign())
	if err != nil || !ok {
		return errors.New("snapshot sync frame signature verification failed")
	}
	return nil
}

func signNodesFrame(frame *protocol.GhostNodesSync, key crypto.PrivKey) (*protocol.GhostNodesSync, error) {
	if key == nil {
		return nil, errors.New("nodes frame signing key is nil")
	}
	body := proto.Clone(frame).(*protocol.GhostNodesSync)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal nodes sync frame: %w", err)
	}
	sign, err := key.Sign(append([]byte(nodesDomain), raw...))
	if err != nil {
		return nil, fmt.Errorf("failed to sign nodes sync frame: %w", err)
	}
	body.Sign = sign
	return body, nil
}

func verifyNodesFrame(frame *protocol.GhostNodesSync, pub crypto.PubKey) error {
	body := proto.Clone(frame).(*protocol.GhostNodesSync)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to marshal nodes sync frame: %w", err)
	}
	ok, err := pub.Verify(append([]byte(nodesDomain), raw...), frame.GetSign())
	if err != nil || !ok {
		return errors.New("nodes sync frame signature verification failed")
	}
	return nil
}

func sortedTags(tags []string) []string {
	out := slices.Clone(tags)
	sort.Strings(out)
	return out
}
