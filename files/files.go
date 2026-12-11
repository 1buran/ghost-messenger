// Package files maps stored FILE messages to local file transfers.
package files

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// FileTransfer is a validated FILE message ready for the UI and the transfer
// worker.
type FileTransfer struct {
	ID        string
	Peer      types.GhostID
	Timestamp int64
	Name      string
	Size      int64
	MIME      string
	SHA       []byte
	Caption   string
}

// Store is the message and runtime storage the repo needs.
type Store interface {
	Message(id []byte) (messages.Message, error)
	SaveMessage(peer types.GhostID, id, data []byte, status messages.Status, direction messages.Direction) ([]byte, error)
	FeedMessages(before []byte, limit int) ([]messages.Message, error)
	LoadMessages(peer types.GhostID, before []byte, limit int) ([]messages.Message, error)
	FailMessage(id []byte) error
	UpdateMessageStatus(id []byte, update func(current messages.Status) messages.Status) error
	LoadRuntime(key string) ([]byte, bool, error)
	SaveRuntime(key string, value []byte) error
	DeleteRuntime(key string) error
}

// Contacts reports whether a peer is a saved contact and resolves its network
// peer ID.
type Contacts interface {
	Saved(id types.GhostID) bool
	PeerID(id types.GhostID) types.PeerID
	PeerIDs(id types.GhostID) ([]types.PeerID, error)
}

// Repo stores FILE messages and resolves them into local transfers. It is a
// storage access layer, not a background service.
type Repo struct {
	store    Store
	contacts Contacts
	dir      string
}

// New returns a Repo that keeps final files in dir. All dependencies must be
// non-nil.
func New(store Store, contacts Contacts, dir string) (*Repo, error) {
	switch {
	case store == nil:
		return nil, errors.New("store is nil")
	case contacts == nil:
		return nil, errors.New("contacts is nil")
	case dir == "":
		return nil, errors.New("files directory is empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("failed to create files directory: %w", err)
	}
	return &Repo{store: store, contacts: contacts, dir: dir}, nil
}

// path returns the local path of a transfer. It is built from the file ID
// alone, so the descriptor name can never escape dir.
func (r *Repo) path(fileID string) string {
	return filepath.Join(r.dir, fileID)
}

// SaveFileTransfer validates a FILE message, stores it durably and returns its
// descriptor. The caller must send the message ACK only after this returns
// without an error.
func (r *Repo) SaveFileTransfer(in *protocol.Incoming) (FileTransfer, error) {
	if in == nil || in.Message == nil {
		return FileTransfer{}, errors.New("incoming message is nil")
	}
	if in.Message.GetType() != protocol.GhostMessage_FILE {
		return FileTransfer{}, errors.New("message is not a file transfer")
	}
	if len(in.Payload) == 0 {
		return FileTransfer{}, errors.New("incoming payload is empty")
	}

	ft, err := parseFileTransfer(in.Message)
	if err != nil {
		return FileTransfer{}, err
	}
	// The transport handler has already verified that the network peer matches
	// the signed sender. ft.Peer is a GhostID, not the raw peer ID, so it must
	// not be compared with in.Peer.String().
	if in.Peer == "" {
		return FileTransfer{}, errors.New("network peer is empty")
	}
	if !r.contacts.Saved(ft.Peer) {
		return FileTransfer{}, errors.New("contact is not saved")
	}

	_, err = r.store.SaveMessage(ft.Peer, []byte(ft.ID), in.Payload, messages.Received, messages.Incoming)
	switch {
	case errors.Is(err, messages.ErrDuplicate):
		stored, loadErr := r.store.Message([]byte(ft.ID))
		if loadErr != nil {
			return FileTransfer{}, fmt.Errorf("failed to load stored file transfer: %w", loadErr)
		}
		if stored.Peer != ft.Peer || stored.Direction != messages.Incoming ||
			!bytes.Equal(stored.Data, in.Payload) {
			return FileTransfer{}, errors.New("file transfer id is already used")
		}
	case err != nil:
		return FileTransfer{}, fmt.Errorf("failed to save file transfer: %w", err)
	}
	return ft, nil
}

func parseFileTransfer(msg *protocol.GhostMessage) (FileTransfer, error) {
	id := msg.GetId()
	if !domain.IsUUID(id) {
		return FileTransfer{}, errors.New("file id is not a UUID")
	}
	from := msg.SenderID()
	if from == "" {
		return FileTransfer{}, errors.New("sender is empty")
	}

	desc := new(protocol.GhostFileTransfer)
	if err := proto.Unmarshal(msg.GetBlob(), desc); err != nil {
		return FileTransfer{}, fmt.Errorf("failed to decode file transfer: %w", err)
	}
	if err := ValidateDescriptor(desc); err != nil {
		return FileTransfer{}, err
	}

	return FileTransfer{
		ID:        id,
		Peer:      from,
		Timestamp: msg.GetTimestamp(),
		Name:      desc.GetName(),
		Size:      int64(desc.GetSize()), //nolint:gosec // validated against MaxInt64
		MIME:      desc.GetMime(),
		SHA:       desc.GetSha256(),
		Caption:   msg.GetText(),
	}, nil
}

// ValidateDescriptor checks the FILE descriptor fields a sender and a receiver
// must agree on. SHA-256 may be empty when a streaming sender cannot hash the
// whole file before the transfer starts.
func ValidateDescriptor(desc *protocol.GhostFileTransfer) error {
	name := desc.GetName()
	switch {
	case name == "":
		return errors.New("file name is empty")
	case name == "." || name == "..":
		return errors.New("file name is invalid")
	case strings.ContainsAny(name, "/\\"):
		return errors.New("file name contains a path separator")
	case strings.ContainsRune(name, 0):
		return errors.New("file name contains a null byte")
	case strings.IndexFunc(name, unicode.IsControl) >= 0:
		return errors.New("file name contains a control character")
	case filepath.Base(name) != name:
		return errors.New("file name is not a base name")
	case len(name) > 255:
		return errors.New("file name is too long")
	}
	if desc.GetSize() > math.MaxInt64 {
		return errors.New("file size is too large")
	}
	if len(desc.GetSha256()) != 0 && len(desc.GetSha256()) != sha256.Size {
		return fmt.Errorf("file sha256 must be %d bytes", sha256.Size)
	}
	return nil
}
