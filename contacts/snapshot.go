package contacts

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/1buran/ghost-messenger/types"
)

// Record is the complete contact state exchanged by contact sync. It carries
// the fields the roster needs to render the contact and message it: the
// account key is the trust anchor, node is the last known device.
type Record struct {
	ID         types.GhostID
	Alias      string
	Node       types.PeerID
	AccountPub []byte
	Bot        bool
	Tags       []string
	// Spec is the base64-encoded bot command manifest. It is empty for a
	// non-bot and for an old client that did not replicate specs yet.
	Spec []byte
}

// Snapshot returns all contacts with their node, account key and tags. The
// records are sorted by ID so a snapshot is deterministic.
func (s *Service) Snapshot() ([]Record, error) {
	contacts := make([]Contact, 0)
	if err := s.repo.LoadPeers(func(id types.GhostID, alias string, bot bool) bool {
		if id == s.self {
			return true
		}
		contacts = append(contacts, Contact{ID: id, Alias: alias, Bot: bot})
		return true
	}); err != nil {
		return nil, fmt.Errorf("failed to iterate contacts: %w", err)
	}

	records := make([]Record, 0, len(contacts))
	for _, contact := range contacts {
		node, err := s.repo.PeerNode(contact.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to load contact %s node: %w", contact.ID, err)
		}
		accountPub, ok, err := s.AccountPub(contact.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to load contact %s account key: %w", contact.ID, err)
		}
		if !ok {
			return nil, fmt.Errorf("contact %s has no account key", contact.ID)
		}
		tags, err := s.repo.LoadTags(contact.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to load contact %s tags: %w", contact.ID, err)
		}
		spec, _ := s.repo.LoadSpec(contact.ID)

		records = append(records, Record{
			ID:         contact.ID,
			Alias:      contact.Alias,
			Node:       node,
			AccountPub: accountPub,
			Bot:        contact.Bot,
			Tags:       tags,
			Spec:       slices.Clone(spec),
		})
	}

	slices.SortFunc(records, func(a, b Record) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return records, nil
}

// ApplySnapshot upserts a verified account contact snapshot. Every record is
// authoritative for its contact: the existing peer record is replaced, so
// removed tags and a cleared bot flag do not survive. Messages are untouched.
// A repeated snapshot writes the same state.
func (s *Service) ApplySnapshot(records []Record) error {
	seen := make(map[types.GhostID]struct{}, len(records))
	for _, record := range records {
		if record.ID == "" {
			return errors.New("contact id is empty")
		}
		if record.Node == "" {
			return fmt.Errorf("contact %s has no node", record.ID)
		}
		if len(record.AccountPub) == 0 {
			return fmt.Errorf("contact %s has no account key", record.ID)
		}
		if _, ok := seen[record.ID]; ok {
			return fmt.Errorf("contact %s is duplicated", record.ID)
		}
		seen[record.ID] = struct{}{}

		// The peer record is replaced rather than updated: this clears the old
		// bot flag and tags before the snapshot state is written back.
		if err := s.repo.DeletePeer(record.ID); err != nil {
			return fmt.Errorf("failed to clear contact %s: %w", record.ID, err)
		}
		if err := s.repo.SavePeerAs(record.ID, record.Node, record.Bot); err != nil {
			return fmt.Errorf("failed to save contact %s: %w", record.ID, err)
		}
		if err := s.repo.SaveAlias(record.ID, record.Alias); err != nil {
			return fmt.Errorf("failed to save contact %s alias: %w", record.ID, err)
		}
		if err := s.repo.SaveAccountPub(record.ID, record.AccountPub); err != nil {
			return fmt.Errorf("failed to save contact %s account key: %w", record.ID, err)
		}
		for _, tag := range record.Tags {
			if err := s.repo.SaveTag(record.ID, tag); err != nil {
				return fmt.Errorf("failed to save contact %s tag %q: %w", record.ID, tag, err)
			}
		}
		if len(record.Spec) > 0 {
			if err := s.repo.UpdateSpec(record.ID, record.Spec); err != nil {
				return fmt.Errorf("failed to save contact %s spec: %w", record.ID, err)
			}
		}
	}
	return nil
}
