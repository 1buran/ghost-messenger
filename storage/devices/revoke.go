package devices

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

const (
	blockedPrefix = "device:blocked:"
	versionPrefix = "device:list-version:"
	revokePrefix  = "device:revoke:"
)

// Block permanently forbids automatic certificate import for id.
func (r *Repo) Block(id types.PeerID) error {
	if id == "" {
		return errors.New("device peer id is empty")
	}
	return dbutil.Save(r.db, blockedPrefix+string(id), []byte{1})
}

// Blocked reports whether id was revoked.
func (r *Repo) Blocked(id types.PeerID) (bool, error) {
	if id == "" {
		return false, nil
	}
	_, err := dbutil.Load(r.db, blockedPrefix+string(id))
	if err != nil {
		if errors.Is(err, badger.ErrKeyNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("failed to load device block: %w", err)
	}
	return true, nil
}

// SaveListVersion stores the newest applied account device-list version.
func (r *Repo) SaveListVersion(account types.GhostID, version uint64) error {
	if account == "" || version == 0 {
		return errors.New("device list version is invalid")
	}
	var data [8]byte
	binary.BigEndian.PutUint64(data[:], version)
	return dbutil.Save(r.db, versionPrefix+string(account), data[:])
}

// ListVersion returns the newest applied account device-list version.
func (r *Repo) ListVersion(account types.GhostID) (uint64, error) {
	if account == "" {
		return 0, nil
	}
	data, err := dbutil.Load(r.db, versionPrefix+string(account))
	if err != nil {
		if errors.Is(err, badger.ErrKeyNotFound) {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to load device list version: %w", err)
	}
	if len(data) != 8 {
		return 0, errors.New("device list version is corrupt")
	}
	return binary.BigEndian.Uint64(data), nil
}

// QueueRevoke stores a signed destroy frame until the target receives it.
func (r *Repo) QueueRevoke(id types.PeerID, frame []byte) error {
	if id == "" || len(frame) == 0 {
		return errors.New("device revoke frame is empty")
	}
	return dbutil.Save(r.db, revokePrefix+string(id), frame)
}

// LoadRevokes iterates over pending signed destroy frames.
func (r *Repo) LoadRevokes(fn func(id types.PeerID, frame []byte) bool) error {
	if fn == nil {
		return errors.New("device revoke callback is nil")
	}
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()
		prefix := []byte(revokePrefix)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			frame, err := item.ValueCopy(nil)
			if err != nil {
				return fmt.Errorf("failed to read device revoke: %w", err)
			}
			id := types.PeerID(string(item.Key()[len(prefix):]))
			if !fn(id, frame) {
				break
			}
		}
		return nil
	})
}

// DeleteRevoke removes a delivered destroy frame.
func (r *Repo) DeleteRevoke(id types.PeerID) error {
	if id == "" {
		return nil
	}
	return dbutil.Delete(r.db, revokePrefix+string(id))
}
