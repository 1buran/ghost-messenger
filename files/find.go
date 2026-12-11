package files

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/transfer"
)

// Find implements transfer.Repo. It resolves an incoming FILE message from a
// saved contact into a local transfer.
func (r *Repo) Find(fileID string) (transfer.Transfer, error) {
	ft, err := r.stored(fileID)
	if err != nil {
		return transfer.Transfer{}, err
	}
	peerIDs, err := r.contacts.PeerIDs(ft.Peer)
	if err != nil {
		return transfer.Transfer{}, fmt.Errorf("failed to load contact peers: %w", err)
	}
	allowed := make([]peer.ID, 0, len(peerIDs))
	for _, id := range peerIDs {
		decoded, err := id.Decode()
		if err != nil {
			return transfer.Transfer{}, fmt.Errorf("failed to decode peer id: %w", err)
		}
		allowed = append(allowed, decoded)
	}
	peerID, err := r.contacts.PeerID(ft.Peer).Decode()
	if err != nil {
		return transfer.Transfer{}, fmt.Errorf("failed to decode peer id: %w", err)
	}

	return transfer.Transfer{
		ID:      ft.ID,
		Peer:    peerID,
		Peers:   allowed,
		PeerKey: string(ft.Peer),
		Path:    r.path(ft.ID),
		Size:    ft.Size,
		SHA:     ft.SHA,
	}, nil
}

// File resolves a stored incoming FILE message for the UI. It applies the same
// access rules as the transfer stream and the download handler.
func (r *Repo) File(fileID string) (FileTransfer, error) {
	return r.stored(fileID)
}

// stored loads and validates the descriptor of a stored incoming FILE message
// from a saved contact. The transfer stream and the download handler share it,
// so their access rules cannot drift apart.
func (r *Repo) stored(fileID string) (FileTransfer, error) {
	if !domain.IsUUID(fileID) {
		return FileTransfer{}, errors.New("file id is not a UUID")
	}

	stored, err := r.store.Message([]byte(fileID))
	if err != nil {
		return FileTransfer{}, fmt.Errorf("failed to load file transfer: %w", err)
	}
	if stored.Direction != messages.Incoming {
		return FileTransfer{}, errors.New("file transfer is not incoming")
	}
	if stored.Status != messages.Received {
		return FileTransfer{}, errors.New("file transfer is not received")
	}
	if !r.contacts.Saved(stored.Peer) {
		return FileTransfer{}, errors.New("contact is not saved")
	}

	msg := new(protocol.GhostMessage)
	if err := proto.Unmarshal(stored.Data, msg); err != nil {
		return FileTransfer{}, fmt.Errorf("failed to decode file transfer: %w", err)
	}
	if msg.GetType() != protocol.GhostMessage_FILE || msg.GetId() != fileID {
		return FileTransfer{}, errors.New("stored message is not the requested file transfer")
	}

	ft, err := parseFileTransfer(msg)
	if err != nil {
		return FileTransfer{}, err
	}
	if ft.Peer != stored.Peer {
		return FileTransfer{}, errors.New("stored file transfer sender does not match the peer")
	}
	return ft, nil
}
