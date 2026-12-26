package devices

import (
	"bytes"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

const waitingPrefix = "certs:waiting-accounts:"

func waitingKey(account types.GhostID, device types.PeerID) string {
	return waitingPrefix + string(account) + ":" + string(device)
}

// SaveWaitingCert stores a verified contact device certificate until its
// contact state is known.
func (r Repo) SaveWaitingCert(
	account types.GhostID,
	device types.PeerID,
	cert *protocol.GhostDeviceCert,
) error {
	if account == "" || device == "" {
		return errors.New("waiting device cert identity is empty")
	}
	if cert == nil {
		return errors.New("waiting device cert is nil")
	}
	data, err := proto.Marshal(cert)
	if err != nil {
		return fmt.Errorf("failed to marshal waiting device cert: %w", err)
	}
	return dbutil.Save(r.db, waitingKey(account, device), data)
}

// DeleteWaitingCert removes a stored waiting certificate.
func (r Repo) DeleteWaitingCert(account types.GhostID, device types.PeerID) error {
	if account == "" || device == "" {
		return nil
	}
	return dbutil.Delete(r.db, waitingKey(account, device))
}

// ListWaitingCerts iterates over waiting certificates in key order.
func (r Repo) ListWaitingCerts(
	fn func(account types.GhostID, device types.PeerID, cert *protocol.GhostDeviceCert) bool,
) error {
	if fn == nil {
		return errors.New("waiting device cert callback is nil")
	}
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix := []byte(waitingPrefix)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			rest := item.Key()[len(prefix):]
			sep := bytes.IndexByte(rest, ':')
			if sep <= 0 || sep == len(rest)-1 {
				return errors.New("waiting device cert key is malformed")
			}
			account := types.GhostID(rest[:sep])
			device := types.PeerID(rest[sep+1:])
			data, err := item.ValueCopy(nil)
			if err != nil {
				return fmt.Errorf("failed to read waiting device cert: %w", err)
			}
			cert := new(protocol.GhostDeviceCert)
			if err := proto.Unmarshal(data, cert); err != nil {
				return fmt.Errorf("failed to unmarshal waiting device cert: %w", err)
			}
			if !fn(account, device, cert) {
				break
			}
		}
		return nil
	})
}
