package contacts

import (
	"fmt"
	"iter"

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
	GhostID(id types.PeerID) types.GhostID
	DeviceAccount(id types.PeerID) (types.GhostID, bool)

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

// fileStore removes local files of a deleted contact.
type fileStore interface {
	DeletePeer(id types.GhostID) error
}

type Service struct {
	repo  Repository
	files fileStore
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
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

// Add saves node under the explicit account ID. The v2 handshake uses it
// because the sender account ID is not derived from the transport PeerID.
func (s *Service) Add(id types.GhostID, node types.PeerID, bot bool) error {
	return s.repo.SavePeerAs(id, node, bot)
}

// PinAccount stores the account public key that a contact is bound to.
func (s *Service) PinAccount(id types.GhostID, pub []byte) error {
	return s.repo.SaveAccountPub(id, pub)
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
func (s *Service) AddTag(id types.GhostID, tag string) error { return s.repo.SaveTag(id, tag) }

// DeleteTag removes a tag from the contact.
func (s *Service) DeleteTag(id types.GhostID, tag string) error {
	return s.repo.DeleteTag(id, tag)
}

// RmbotPending reports whether the contact is queued for removal and must be
// hidden from the roster until its data is deleted.
func (s *Service) RmbotPending(id types.GhostID) bool { return s.repo.RmbotPending(id) }

func (s *Service) PeerAddressMatch(peerID peer.ID, rawGhostID string) bool {
	return types.GhostID(rawGhostID) == s.repo.GhostID(types.PeerID(peerID.String()))
}

// Delete removes the contact and everything stored for it: the conversation,
// the bot spec (bots only) and the peer record with its alias and flags. The
// peer record goes last, so a failure leaves the contact record in place
// instead of a peer whose data is already gone.
func (s *Service) Delete(id types.GhostID) error {
	if s.files != nil {
		if err := s.files.DeletePeer(id); err != nil {
			return fmt.Errorf("failed to delete the contact files: %w", err)
		}
	}
	if err := s.repo.DeleteMessages(id); err != nil {
		return fmt.Errorf("failed to delete the conversation: %w", err)
	}
	if s.repo.BotFlag(id) {
		if err := s.repo.DeleteSpec(id); err != nil {
			return fmt.Errorf("failed to delete the bot spec: %w", err)
		}
	}
	if err := s.repo.DeletePeer(id); err != nil {
		return fmt.Errorf("failed to delete the peer: %w", err)
	}
	return nil
}

func (s *Service) SetAlias(id types.GhostID, alias string) {
	if err := s.repo.SaveAlias(id, alias); err != nil {
		fmt.Printf("GHOST: save alias to storage error: %s", err)
	}
}

func (s *Service) SetBot(id types.GhostID) {
	if err := s.repo.MarkPeerAsBot(id); err != nil {
		fmt.Printf("GHOST: save bot flag error: %s", err)
	}
}

func (s *Service) All() iter.Seq[Contact] {
	return func(yield func(Contact) bool) {
		_ = s.repo.LoadPeers(func(id types.GhostID, alias string, bot bool) bool {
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
