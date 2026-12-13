package contacts

import (
	"fmt"
	"iter"
	"slices"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/types"
)

type Repository interface {
	// peers contract:
	Alias(id types.GhostID) string
	AliasPeer(id types.PeerID) string
	DeletePeer(id types.GhostID) error
	MarkPeerAsBot(id types.GhostID) error
	SaveAlias(id types.GhostID, alias string) error
	LoadPeers(fn func(id types.GhostID, alias string, bot bool) bool) error
	BotFlag(id types.GhostID) bool
	SavePeer(id types.PeerID, bot bool) error
	SavePeerAs(id types.GhostID, node types.PeerID, bot bool) error
	SaveAccountPub(id types.GhostID, pub []byte) error
	AccountPub(id types.GhostID) ([]byte, bool, error)
	PeerSaved(id types.GhostID) bool
	PeerNode(id types.GhostID) (types.PeerID, error)
	ContactNodes(id types.GhostID) ([]types.PeerID, error)
	GhostID(id types.PeerID) types.GhostID
	DeviceAccount(id types.PeerID) (types.GhostID, bool)

	// replicated contact state contract:
	LoadContactState(id types.GhostID) (State, bool, error)
	LoadContactStates() ([]State, error)
	MergeContactState(in State) (State, bool, error)

	// tags contract:
	LoadTags(id types.GhostID) ([]string, error)
	SaveTag(id types.GhostID, tag string) error
	DeleteTag(id types.GhostID, tag string) error

	// messages contract:
	DeleteMessages(id types.GhostID) error

	// rmbot contract:
	RmbotPending(id types.GhostID) bool

	// rooms contract:
	SaveRoom(room string) error
	DeleteRoom(room string) error

	// specs contract:
	DeleteSpec(id types.GhostID) error
	LoadSpec(id types.GhostID) ([]byte, error)
	UpdateSpec(id types.GhostID, bs64 []byte) error
}

type Contact struct {
	ID    types.GhostID
	Alias string
	Bot   bool
}

// Observer receives every replicated contact state that changed locally or was
// merged from another device.
type Observer interface {
	ContactChanged(State)
}

// fileStore removes local files of a deleted contact.
type fileStore interface {
	DeletePeer(id types.GhostID) error
}

type Service struct {
	repo     Repository
	files    fileStore
	observer Observer
	self     types.GhostID
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// SetSelf sets the local account id so it is never exposed as a contact.
func (s *Service) SetSelf(id types.GhostID) { s.self = id }

// SetObserver installs the replicated-state observer. It is a setter because
// the syncer depends on the roster while the roster needs to publish changes.
func (s *Service) SetObserver(observer Observer) {
	s.observer = observer
}

// SetFileStore installs the local file cleanup used by Delete. It is a setter
// because the files repo needs this service to check saved contacts, so the two
// cannot be constructor arguments of each other. A nil store disables cleanup.
//
// todo: investigate this dependency cycle later: files.Repo needs
// contacts.Saved, while contacts needs files.DeletePeer. This probably means
// one responsibility leaked across the boundary; split it instead of keeping
// the setter.
func (s *Service) SetFileStore(files fileStore) {
	s.files = files
}

func (s *Service) PeerID(id types.GhostID) types.PeerID {
	node, _ := s.repo.PeerNode(id)
	return node
}

// PeerIDs returns every known transport node of the contact account: the
// stored contact node and the devices with a saved account certificate. The
// returned slice is read-only.
func (s *Service) PeerIDs(id types.GhostID) ([]types.PeerID, error) {
	return s.repo.ContactNodes(id)
}

func (s *Service) Saved(id types.GhostID) bool      { return s.repo.PeerSaved(id) }
func (s *Service) Bot(id types.GhostID) bool        { return s.repo.BotFlag(id) }
func (s *Service) Alias(id types.GhostID) string    { return s.repo.Alias(id) }
func (s *Service) AliasPeer(id types.PeerID) string { return s.repo.AliasPeer(id) }
func (s *Service) ID(node types.PeerID) types.GhostID {
	if id, ok := s.repo.DeviceAccount(node); ok {
		return id
	}
	return s.repo.GhostID(node)
}

// States returns every replicated contact state, including deleted contacts.
func (s *Service) States() ([]State, error) {
	return s.repo.LoadContactStates()
}

// MergeState applies one remote state and publishes the result when it changed.
func (s *Service) MergeState(in State) (State, bool, error) {
	out, changed, err := s.repo.MergeContactState(in)
	if err != nil {
		return State{}, false, err
	}
	if changed {
		s.notify(out)
	}
	return out, changed, nil
}

// EnsureStates creates initial replicated states for contacts written before
// the CRDT state existed and folds an already stored bot spec into an existing
// state. It is safe to call on every start.
func (s *Service) EnsureStates() error {
	type item struct {
		id  types.GhostID
		bot bool
	}
	items := make([]item, 0)
	if err := s.repo.LoadPeers(func(id types.GhostID, _ string, bot bool) bool {
		items = append(items, item{id: id, bot: bot})
		return true
	}); err != nil {
		return fmt.Errorf("failed to list contacts for state bootstrap: %w", err)
	}

	for _, item := range items {
		state, ok, err := s.repo.LoadContactState(item.id)
		if err != nil {
			return err
		}
		if ok && !state.Deleted() {
			spec := s.loadSpec(item.id)
			if len(state.Record.Spec) > 0 || len(spec) == 0 {
				continue
			}
			state.Record.Spec = slices.Clone(spec)
			state.Record.Bot = true
			state.UpdatedAt = time.Now().UnixNano()
			if _, _, err := s.repo.MergeContactState(state); err != nil {
				return err
			}
			continue
		}
		if ok && state.Deleted() {
			continue
		}
		record, saved, err := s.record(item.id)
		if err != nil {
			return err
		}
		if !saved {
			continue
		}
		record.Bot = item.bot
		if _, _, err := s.repo.MergeContactState(State{
			Record:    record,
			Operation: OperationUpdate,
			UpdatedAt: time.Now().UnixNano(),
		}); err != nil {
			return err
		}
	}
	return nil
}

// Add saves node under the explicit account ID. The v2 handshake uses it
// because the sender account ID is not derived from the transport PeerID.
func (s *Service) Add(id types.GhostID, node types.PeerID, bot bool) error {
	accountPub, err := s.accountPubForNode(id, node)
	if err != nil {
		return err
	}
	record := Record{
		ID:         id,
		Alias:      "ghost-" + string(id),
		Node:       node,
		AccountPub: accountPub,
		Bot:        bot,
	}
	return s.saveRecord(record)
}

// PinAccount stores the account public key that a contact is bound to. A
// registered contact also publishes the updated replicated state.
func (s *Service) PinAccount(id types.GhostID, pub []byte) error {
	if err := s.repo.SaveAccountPub(id, pub); err != nil {
		return err
	}
	record, ok, err := s.record(id)
	if err != nil || !ok {
		return err
	}
	record.AccountPub = slices.Clone(pub)
	return s.saveRecord(record)
}

// AccountPub returns the pinned account public key and whether it exists. For
// legacy contacts the key is derived from :node and pinned on first use.
func (s *Service) AccountPub(id types.GhostID) ([]byte, bool, error) {
	pub, ok, err := s.repo.AccountPub(id)
	if err != nil || ok {
		return pub, ok, err
	}

	node := s.PeerID(id)
	if node == "" {
		return nil, false, nil
	}
	p, err := node.Decode()
	if err != nil {
		return nil, false, fmt.Errorf("failed to decode contact node: %w", err)
	}
	key, err := p.ExtractPublicKey()
	if err != nil {
		return nil, false, fmt.Errorf("failed to extract contact account key: %w", err)
	}
	raw, err := crypto.MarshalPublicKey(key)
	if err != nil {
		return nil, false, fmt.Errorf("failed to marshal contact account key: %w", err)
	}
	if err := s.repo.SaveAccountPub(id, raw); err != nil {
		return nil, false, fmt.Errorf("failed to pin contact account key: %w", err)
	}
	return raw, true, nil
}

// Tags returns the tags of the contact.
func (s *Service) Tags(id types.GhostID) ([]string, error) { return s.repo.LoadTags(id) }

// AddTag adds a tag to the contact.
func (s *Service) AddTag(id types.GhostID, tag string) error {
	record, ok, err := s.record(id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("contact %s is not saved", id)
	}
	if slices.Contains(record.Tags, tag) {
		return nil
	}
	record.Tags = append(record.Tags, tag)
	return s.saveRecord(record)
}

// DeleteTag removes a tag from the contact.
func (s *Service) DeleteTag(id types.GhostID, tag string) error {
	record, ok, err := s.record(id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("contact %s is not saved", id)
	}
	tags := slices.DeleteFunc(slices.Clone(record.Tags), func(item string) bool { return item == tag })
	if len(tags) == len(record.Tags) {
		return nil
	}
	record.Tags = tags
	return s.saveRecord(record)
}

// RmbotPending reports whether the contact is queued for removal and must be
// hidden from the roster until its data is deleted.
func (s *Service) RmbotPending(id types.GhostID) bool { return s.repo.RmbotPending(id) }

func (s *Service) PeerAddressMatch(peerID peer.ID, rawGhostID string) bool {
	return types.GhostID(rawGhostID) == s.repo.GhostID(types.PeerID(peerID.String()))
}

// Delete records the contact as deleted before removing its local data. If the
// cleanup fails, the account devices still agree that the contact no longer
// exists.
func (s *Service) Delete(id types.GhostID) error {
	state, ok, err := s.repo.LoadContactState(id)
	if err != nil {
		return fmt.Errorf("failed to load contact state: %w", err)
	}
	if !ok {
		if record, saved, recErr := s.record(id); recErr != nil {
			return recErr
		} else if saved {
			state.Record = record
		}
		state.Record.ID = id
	}
	if !state.Deleted() {
		state.Record.Bot = s.repo.BotFlag(id)
	}
	state.Operation = OperationDelete
	state.UpdatedAt = time.Now().UnixNano()
	out, changed, err := s.repo.MergeContactState(state)
	if err != nil {
		return fmt.Errorf("failed to delete the contact state: %w", err)
	}
	if !changed || !out.Deleted() {
		return fmt.Errorf("contact %s has a newer state", id)
	}
	s.notify(out)
	return s.purge(out)
}

// Purge deletes the local files, conversation and bot spec of a deleted
// contact. It leaves an active contact untouched, is idempotent and safe to
// retry.
func (s *Service) Purge(id types.GhostID) error {
	state, ok, err := s.repo.LoadContactState(id)
	if err != nil {
		return fmt.Errorf("failed to load contact state: %w", err)
	}
	if ok && !state.Deleted() {
		return nil
	}
	return s.purge(state)
}

func (s *Service) purge(state State) error {
	id := state.Record.ID
	if s.files != nil {
		if err := s.files.DeletePeer(id); err != nil {
			return fmt.Errorf("failed to delete the contact files: %w", err)
		}
	}
	if err := s.repo.DeleteMessages(id); err != nil {
		return fmt.Errorf("failed to delete the conversation: %w", err)
	}
	if state.Record.Bot {
		if err := s.repo.DeleteSpec(id); err != nil {
			return fmt.Errorf("failed to delete the bot spec: %w", err)
		}
	}
	return nil
}

func (s *Service) SetAlias(id types.GhostID, alias string) {
	if deleted, err := s.deletedState(id); err != nil {
		fmt.Printf("GHOST: load contact state error: %s", err)
		return
	} else if deleted {
		return
	}
	record, ok, err := s.record(id)
	if err != nil {
		fmt.Printf("GHOST: load contact for alias error: %s", err)
		return
	}
	if !ok {
		if err := s.repo.SaveAlias(id, alias); err != nil {
			fmt.Printf("GHOST: save alias to storage error: %s", err)
		}
		return
	}
	record.Alias = alias
	if err := s.saveRecord(record); err != nil {
		fmt.Printf("GHOST: save alias to storage error: %s", err)
	}
}

func (s *Service) SetBot(id types.GhostID) {
	if deleted, err := s.deletedState(id); err != nil {
		fmt.Printf("GHOST: load contact state error: %s", err)
		return
	} else if deleted {
		return
	}
	record, ok, err := s.record(id)
	if err != nil {
		fmt.Printf("GHOST: load contact for bot flag error: %s", err)
		return
	}
	if !ok {
		if err := s.repo.MarkPeerAsBot(id); err != nil {
			fmt.Printf("GHOST: save bot flag error: %s", err)
		}
		return
	}
	if record.Bot {
		return
	}
	record.Bot = true
	if err := s.saveRecord(record); err != nil {
		fmt.Printf("GHOST: save bot flag error: %s", err)
	}
}

func (s *Service) All() iter.Seq[Contact] {
	return func(yield func(Contact) bool) {
		_ = s.repo.LoadPeers(func(id types.GhostID, alias string, bot bool) bool {
			if id == s.self {
				return true
			}
			contact := Contact{ID: id, Alias: alias, Bot: bot}
			return yield(contact)
		})
	}
}

func (s *Service) JoinRoom(room string) {
	if err := s.repo.SaveRoom(room); err != nil {
		fmt.Printf("GHOST: save room error: %s", err)
	}
}

func (s *Service) ExitRoom(room string) {
	if err := s.repo.DeleteRoom(room); err != nil {
		fmt.Printf("GHOST: delete room error: %s", err)
	}
}

func (s *Service) UpdateBotSpec(bot types.GhostID, bs64 []byte) {
	if err := s.repo.UpdateSpec(bot, bs64); err != nil {
		fmt.Printf("GHOST: update spec error: %s", err)
		return
	}
	record, ok, err := s.record(bot)
	if err != nil || !ok {
		return
	}
	record.Bot = true
	record.Spec = slices.Clone(bs64)
	if err := s.saveRecord(record); err != nil {
		fmt.Printf("GHOST: update spec state error: %s", err)
	}
}

func (s *Service) DeleteBotSpec(bot types.GhostID) {
	if err := s.repo.DeleteSpec(bot); err != nil {
		fmt.Printf("GHOST: delete spec error: %s", err)
	}
}

func (s *Service) LoadBotSpec(bot types.GhostID) (data []byte) {
	var err error
	if data, err = s.repo.LoadSpec(bot); err != nil {
		return nil
	}
	return
}

// loadSpec returns a stored bot manifest, treating a missing key as no spec.
func (s *Service) loadSpec(id types.GhostID) []byte {
	spec, err := s.repo.LoadSpec(id)
	if err != nil {
		return nil
	}
	return slices.Clone(spec)
}

func (s *Service) saveRecord(record Record) error {
	out, changed, err := s.repo.MergeContactState(State{
		Record:    record,
		Operation: OperationUpdate,
		UpdatedAt: time.Now().UnixNano(),
	})
	if err != nil {
		return err
	}
	if !changed {
		return fmt.Errorf("contact %s has a newer state", record.ID)
	}
	s.notify(out)
	return nil
}

func (s *Service) deletedState(id types.GhostID) (bool, error) {
	state, ok, err := s.repo.LoadContactState(id)
	if err != nil || !ok {
		return false, err
	}
	return state.Deleted(), nil
}

func (s *Service) notify(state State) {
	if s.observer != nil {
		s.observer.ContactChanged(state)
	}
}

// record returns the current contact record. A deleted contact has no usable
// record for edits; a missing state falls back to the existing peer projection.
func (s *Service) record(id types.GhostID) (Record, bool, error) {
	state, ok, err := s.repo.LoadContactState(id)
	if err != nil {
		return Record{}, false, fmt.Errorf("failed to load contact state: %w", err)
	}
	if ok {
		if state.Deleted() {
			return Record{}, false, nil
		}
		record := state.Record
		if len(record.Spec) == 0 {
			record.Spec = s.loadSpec(id)
		}
		return record, true, nil
	}
	if !s.repo.PeerSaved(id) {
		return Record{}, false, nil
	}
	node, err := s.repo.PeerNode(id)
	if err != nil {
		return Record{}, false, fmt.Errorf("failed to load contact node: %w", err)
	}
	pub, ok, err := s.AccountPub(id)
	if err != nil {
		return Record{}, false, err
	}
	if !ok {
		return Record{}, false, fmt.Errorf("contact %s has no account key", id)
	}
	tags, err := s.repo.LoadTags(id)
	if err != nil {
		return Record{}, false, fmt.Errorf("failed to load contact tags: %w", err)
	}
	spec := s.loadSpec(id)
	return Record{
		ID:         id,
		Alias:      s.repo.Alias(id),
		Node:       node,
		AccountPub: pub,
		Bot:        s.repo.BotFlag(id),
		Tags:       tags,
		Spec:       slices.Clone(spec),
	}, true, nil
}

func (s *Service) accountPubForNode(id types.GhostID, node types.PeerID) ([]byte, error) {
	if pub, ok, err := s.repo.AccountPub(id); err != nil {
		return nil, fmt.Errorf("failed to load contact account key: %w", err)
	} else if ok {
		return pub, nil
	}
	decoded, err := node.Decode()
	if err != nil {
		return nil, fmt.Errorf("failed to decode contact node: %w", err)
	}
	key, err := decoded.ExtractPublicKey()
	if err != nil {
		return nil, fmt.Errorf("failed to extract contact account key: %w", err)
	}
	pub, err := crypto.MarshalPublicKey(key)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal contact account key: %w", err)
	}
	return pub, nil
}
