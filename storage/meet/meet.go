// Package meet stores pending MEET requests of the contact identity.
package meet

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

const (
	keyPrefix    = "meet:"
	inPrefix     = keyPrefix + "in:"
	outPrefix    = keyPrefix + "out:"
	acceptPrefix = keyPrefix + "accept:"

	// requestTTL bounds how long a request waits for an answer. A stale request
	// must not auto-accept a MEET months later or stay in the nearby list.
	requestTTL = 7 * 24 * time.Hour

	// outUnsent and outDelivered mark whether a MEET_REQUEST reached the peer
	// and was acknowledged. The request itself stays until the answer or the TTL.
	outUnsent    byte = 0
	outDelivered byte = 1
)

// Repo stores pending meet requests in BadgerDB. Incoming requests are kept
// with the peer and the name they announced; outgoing requests keep the peer so
// a background sender can retry delivery after a restart.
type Repo struct {
	db *badger.DB
}

// New returns a Repo backed by db.
func New(db *badger.DB) *Repo { return &Repo{db: db} }

// SaveIn stores an incoming request from node. A repeated request from the
// same peer refreshes the entry and its TTL.
func (r Repo) SaveIn(id types.GhostID, node types.PeerID, alias string) error {
	if id == "" || node == "" {
		return errors.New("meet request has an empty id or peer")
	}
	if alias == "" {
		return errors.New("meet request has an empty alias")
	}
	return update(r.db, func(txn *badger.Txn) error {
		return txn.SetEntry(badger.NewEntry(
			[]byte(inPrefix+string(id)), encode(node, alias),
		).WithTTL(requestTTL))
	})
}

// PopIn returns and removes the request of id in one transaction, so two
// concurrent accepts cannot both save the same peer.
func (r Repo) PopIn(id types.GhostID) (types.PeerID, string, bool, error) {
	key := []byte(inPrefix + string(id))

	var (
		node  types.PeerID
		alias string
		ok    bool
	)
	err := update(r.db, func(txn *badger.Txn) error {
		node, alias, ok = "", "", false

		item, err := txn.Get(key)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		value, err := item.ValueCopy(nil)
		if err != nil {
			return err
		}
		if node, alias, err = decode(value); err != nil {
			return err
		}

		ok = true
		return txn.Delete(key)
	})
	return node, alias, ok, err
}

// NextIn returns the first pending incoming request in key order. It is
// what the client shows after a restart, before another MEET arrives.
func (r Repo) NextIn() (types.GhostID, types.PeerID, string, bool, error) {
	prefix := []byte(inPrefix)

	var (
		id    types.GhostID
		node  types.PeerID
		alias string
		ok    bool
	)
	err := r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			if ok {
				break
			}

			item := it.Item()
			value, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			if node, alias, err = decode(value); err != nil {
				return err
			}

			id = types.GhostID(item.Key()[len(prefix):])
			ok = true
		}
		return nil
	})
	return id, node, alias, ok, err
}

// EachInMeet iterates over incoming requests in key order. The callback sees
// the id and the name the peer announced; it stops when the callback returns
// false.
func (r Repo) EachInMeet(fn func(id types.GhostID, alias string) bool) error {
	prefix := []byte(inPrefix)
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			value, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			_, alias, err := decode(value)
			if err != nil {
				return err
			}
			id := types.GhostID(item.Key()[len(prefix):])
			if !fn(id, alias) {
				break
			}
		}
		return nil
	})
}

// DeleteIn drops the request of id; a missing entry is not an error.
func (r Repo) DeleteIn(id types.GhostID) error {
	if id == "" {
		return errors.New("meet request id is empty")
	}
	return update(r.db, func(txn *badger.Txn) error {
		return txn.Delete([]byte(inPrefix + string(id)))
	})
}

// SaveAccept records that a MEET_ACCEPT to node at id must be delivered. The
// answer was accepted while the requester was offline; the background scan
// retries it until the stream is written.
func (r Repo) SaveAccept(id types.GhostID, node types.PeerID) error {
	if id == "" || node == "" {
		return errors.New("meet accept has an empty id or peer")
	}
	return update(r.db, func(txn *badger.Txn) error {
		return txn.SetEntry(badger.NewEntry(
			[]byte(acceptPrefix+string(id)), []byte(node),
		).WithTTL(requestTTL))
	})
}

// EachAccept iterates over pending outgoing accepts in key order. The callback
// stops when it returns false.
func (r Repo) EachAccept(fn func(id types.GhostID, node types.PeerID) bool) error {
	prefix := []byte(acceptPrefix)
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			value, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			id := types.GhostID(item.Key()[len(prefix):])
			if !fn(id, types.PeerID(value)) {
				break
			}
		}
		return nil
	})
}

// DeleteAccept drops a pending accept of id; a missing entry is not an error.
func (r Repo) DeleteAccept(id types.GhostID) error {
	if id == "" {
		return errors.New("meet accept id is empty")
	}
	return update(r.db, func(txn *badger.Txn) error {
		return txn.Delete([]byte(acceptPrefix + string(id)))
	})
}

// SaveOut records that a MEET to node is pending. A repeated request refreshes
// the entry, its TTL and resets the delivered marker.
func (r Repo) SaveOut(id types.GhostID, node types.PeerID) error {
	if id == "" || node == "" {
		return errors.New("meet request has an empty id or peer")
	}
	return update(r.db, func(txn *badger.Txn) error {
		return txn.SetEntry(badger.NewEntry(
			[]byte(outPrefix+string(id)), encodeOut(node, false),
		).WithTTL(requestTTL))
	})
}

// MarkOutDelivered records that the peer acknowledged the MEET_REQUEST. The
// entry stays until the answer or the TTL; the marker only stops redelivery.
// It reports whether the request still existed.
func (r Repo) MarkOutDelivered(id types.GhostID) (bool, error) {
	if id == "" {
		return false, errors.New("meet request id is empty")
	}
	key := []byte(outPrefix + string(id))

	var marked bool
	err := update(r.db, func(txn *badger.Txn) error {
		marked = false

		item, err := txn.Get(key)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		value, err := item.ValueCopy(nil)
		if err != nil {
			return err
		}
		node, delivered, err := decodeOut(value)
		if err != nil {
			return err
		}
		if delivered {
			marked = true
			return nil
		}

		entry := badger.NewEntry(key, encodeOut(node, true))
		if expires := item.ExpiresAt(); expires > 0 {
			if expires > math.MaxInt64 {
				return fmt.Errorf("meet request expiry is out of range: %d", expires)
			}
			ttl := time.Until(time.Unix(int64(expires), 0))
			if ttl <= 0 {
				return nil
			}
			entry = entry.WithTTL(ttl)
		} else {
			entry = entry.WithTTL(requestTTL)
		}

		marked = true
		return txn.SetEntry(entry)
	})
	return marked, err
}

// EachOutMeet iterates over outgoing requests. The callback sees the peer and
// whether the request was already acknowledged, so delivery can be retried
// without the contact repository.
func (r Repo) EachOutMeet(fn func(id types.GhostID, node types.PeerID, delivered bool) bool) error {
	prefix := []byte(outPrefix)
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			value, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			node, delivered, err := decodeOut(value)
			if err != nil {
				return err
			}
			id := types.GhostID(item.Key()[len(prefix):])
			if !fn(id, node, delivered) {
				break
			}
		}
		return nil
	})
}

// PopOut atomically checks and removes the outgoing request of id. It
// reports whether the answer belongs to a request that was sent before.
func (r Repo) PopOut(id types.GhostID) (bool, error) {
	key := []byte(outPrefix + string(id))

	var ok bool
	err := update(r.db, func(txn *badger.Txn) error {
		ok = false

		if _, err := txn.Get(key); errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		} else if err != nil {
			return err
		}

		ok = true
		return txn.Delete(key)
	})
	return ok, err
}

// IsRequested reports whether a MEET to id waits for an answer.
func (r Repo) IsRequested(id types.GhostID) (bool, error) {
	_, err := dbutil.Load(r.db, outPrefix+string(id))
	if errors.Is(err, badger.ErrKeyNotFound) {
		return false, nil
	}
	return err == nil, err
}

// DeleteInOut drops both directions of the handshake for id. It is used when the peer
// becomes a contact through another path: a stale request must not outlive it.
func (r Repo) DeleteInOut(id types.GhostID) error {
	if id == "" {
		return errors.New("meet request id is empty")
	}
	return update(r.db, func(txn *badger.Txn) error {
		if err := txn.Delete([]byte(inPrefix + string(id))); err != nil {
			return err
		}
		return txn.Delete([]byte(outPrefix + string(id)))
	})
}

// update runs fn and retries a badger transaction conflict. The conflict is
// expected when a MEET answer arrives while the user accepts another request.
func update(db *badger.DB, fn func(txn *badger.Txn) error) error {
	for range 10 {
		if err := db.Update(fn); !errors.Is(err, badger.ErrConflict) {
			return err
		}
	}
	return badger.ErrConflict
}

// encode stores the peer and the name as peerID + "\n" + alias. A peer ID is
// base58 and cannot contain the separator, while the alias may.
func encode(node types.PeerID, alias string) []byte {
	value := make([]byte, 0, len(node)+1+len(alias))
	value = append(value, node...)
	value = append(value, '\n')
	value = append(value, alias...)
	return value
}

func encodeOut(node types.PeerID, delivered bool) []byte {
	flag := outUnsent
	if delivered {
		flag = outDelivered
	}
	value := make([]byte, 0, 1+len(node))
	value = append(value, flag)
	return append(value, node...)
}

func decodeOut(value []byte) (types.PeerID, bool, error) {
	if len(value) == 0 {
		return "", false, errors.New("malformed outgoing meet request")
	}
	switch value[0] {
	case outUnsent, outDelivered:
		if len(value) == 1 {
			return "", false, errors.New("malformed outgoing meet request")
		}
		return types.PeerID(value[1:]), value[0] == outDelivered, nil
	default:
		// Entries written before the delivered marker stored the peer as is.
		return types.PeerID(value), false, nil
	}
}

func decode(value []byte) (types.PeerID, string, error) {
	node, alias, ok := bytes.Cut(value, []byte{'\n'})
	if !ok || len(node) == 0 || len(alias) == 0 {
		return "", "", fmt.Errorf("malformed meet request: %d bytes", len(value))
	}
	return types.PeerID(node), string(alias), nil
}
