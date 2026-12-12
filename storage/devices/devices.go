// Package devices stores verified device certificates by transport PeerID.
package devices

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

const keyPrefix = "device:certs:"

// Repo stores device certificates in BadgerDB.
type Repo struct {
	db *badger.DB
}

// New returns a device certificate repository.
func New(db *badger.DB) *Repo {
	return &Repo{db: db}
}

// Key returns the storage key of a device certificate.
func (r Repo) Key(id types.PeerID) string { return keyPrefix + string(id) }

// Save stores the certificate issued for the device.
func (r Repo) Save(id types.PeerID, cert *protocol.GhostDeviceCert) error {
	if id == "" {
		return errors.New("device peer id is empty")
	}
	if cert == nil {
		return errors.New("device cert is nil")
	}
	data, err := proto.Marshal(cert)
	if err != nil {
		return fmt.Errorf("failed to marshal device cert: %w", err)
	}
	return dbutil.Save(r.db, r.Key(id), data)
}

// Load returns the stored certificate and whether it exists.
func (r Repo) Load(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	if id == "" {
		return nil, false, nil
	}
	data, err := dbutil.Load(r.db, r.Key(id))
	if errors.Is(err, badger.ErrKeyNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("failed to load device cert: %w", err)
	}
	cert := new(protocol.GhostDeviceCert)
	if err := proto.Unmarshal(data, cert); err != nil {
		return nil, false, fmt.Errorf("failed to unmarshal device cert: %w", err)
	}
	return cert, true, nil
}

// List iterates over stored device certificates in key order.
func (r Repo) List(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error {
	if fn == nil {
		return errors.New("device list callback is nil")
	}
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix := []byte(keyPrefix)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			key := item.Key()
			if len(key) <= len(prefix) {
				continue
			}
			id := types.PeerID(string(key[len(prefix):]))
			data, err := item.ValueCopy(nil)
			if err != nil {
				return fmt.Errorf("failed to read device cert: %w", err)
			}
			cert := new(protocol.GhostDeviceCert)
			if err := proto.Unmarshal(data, cert); err != nil {
				return fmt.Errorf("failed to unmarshal device cert: %w", err)
			}
			if !fn(id, cert) {
				break
			}
		}
		return nil
	})
}

// Delete removes the stored certificate of the device.
func (r Repo) Delete(id types.PeerID) error {
	if id == "" {
		return nil
	}
	return dbutil.Delete(r.db, r.Key(id))
}
