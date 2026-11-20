package files

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/transfer"
	"github.com/1buran/ghost-messenger/types"
)

const deletePageSize = 100

// Delete removes the final file, its .part file and the transfer cursor. It
// must run before the message body is wiped: the cursor key includes the
// descriptor SHA-256. A missing or non-FILE message only removes the paths.
func (r *Repo) Delete(fileID string) error {
	if !domain.IsUUID(fileID) {
		return errors.New("file id is not a UUID")
	}
	if err := r.deletePaths(fileID); err != nil {
		return err
	}

	stored, err := r.store.Message([]byte(fileID))
	switch {
	case errors.Is(err, messages.ErrDeleted), errors.Is(err, messages.ErrNotFound):
		return nil
	case err != nil:
		return fmt.Errorf("failed to load file transfer: %w", err)
	}
	return r.deleteCursor(stored)
}

// DeletePeer removes every file and cursor of the peer before its messages are
// wiped.
func (r *Repo) DeletePeer(peer types.GhostID) error {
	if peer == "" {
		return errors.New("peer is empty")
	}

	var before []byte
	for {
		page, err := r.store.LoadMessages(peer, before, deletePageSize)
		if err != nil {
			return fmt.Errorf("failed to load messages of the peer: %w", err)
		}
		for _, msg := range page {
			if err := r.deleteMessage(msg); err != nil {
				return err
			}
		}
		if len(page) < deletePageSize {
			return nil
		}
		before = page[0].Cursor
	}
}

func (r *Repo) deleteMessage(stored messages.Message) error {
	target := new(protocol.GhostMessage)
	if err := proto.Unmarshal(stored.Data, target); err != nil {
		return fmt.Errorf("failed to decode message: %w", err)
	}
	if target.GetType() != protocol.GhostMessage_FILE {
		return nil
	}
	if err := r.deletePaths(target.GetId()); err != nil {
		return err
	}
	return r.deleteCursor(stored)
}

func (r *Repo) deleteCursor(stored messages.Message) error {
	target := new(protocol.GhostMessage)
	if err := proto.Unmarshal(stored.Data, target); err != nil {
		return fmt.Errorf("failed to decode file transfer: %w", err)
	}
	if target.GetType() != protocol.GhostMessage_FILE {
		return nil
	}

	desc := new(protocol.GhostFileTransfer)
	if err := proto.Unmarshal(target.GetBlob(), desc); err != nil {
		return fmt.Errorf("failed to decode file transfer descriptor: %w", err)
	}
	key := transfer.Key(string(stored.Peer), target.GetId(), desc.GetSha256())
	if err := r.store.DeleteRuntime(key); err != nil {
		return fmt.Errorf("failed to delete transfer cursor: %w", err)
	}
	return nil
}

func (r *Repo) deletePaths(fileID string) error {
	for _, path := range []string{
		filepath.Join(r.dir, fileID),
		filepath.Join(r.dir, fileID) + ".part",
	} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to delete %q: %w", path, err)
		}
	}
	return nil
}
