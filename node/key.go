package node

import (
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"
	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/storage/dbutil"
)

const keyName = "ghost.key"

// ErrKeyNotFound reports that the device has no local key yet.
var ErrKeyNotFound = errors.New("local key has not been created yet")

// keyStore is the only storage capability the key helpers need.
type keyStore interface {
	Database() *badger.DB
}

// LoadKey returns the stored private key. It returns ErrKeyNotFound when the
// store has no key yet.
func LoadKey(store keyStore) (crypto.PrivKey, error) {
	data, err := dbutil.Load(store.Database(), keyName)
	if errors.Is(err, badger.ErrKeyNotFound) {
		return nil, ErrKeyNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load key: %w", err)
	}

	priv, err := crypto.UnmarshalPrivateKey(data)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal key: %w", err)
	}
	return priv, nil
}

// CreateKey generates and stores a new Ed25519 private key. It refuses to
// overwrite an existing key.
func CreateKey(store keyStore) (crypto.PrivKey, error) {
	if _, err := LoadKey(store); err == nil {
		return nil, errors.New("key already exists")
	} else if !errors.Is(err, ErrKeyNotFound) {
		return nil, err
	}

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate key: %w", err)
	}
	data, err := crypto.MarshalPrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal key: %w", err)
	}
	if err := dbutil.Save(store.Database(), keyName, data); err != nil {
		return nil, fmt.Errorf("failed to save key: %w", err)
	}
	return priv, nil
}

// LoadOrCreateKey loads the stored key or creates the first one. The explicit
// LoadKey/CreateKey pair is preferred when the caller has to distinguish a
// fresh install from an existing identity.
func LoadOrCreateKey(store keyStore) (crypto.PrivKey, error) {
	priv, err := LoadKey(store)
	if errors.Is(err, ErrKeyNotFound) {
		return CreateKey(store)
	}
	if err != nil {
		return nil, err
	}
	return priv, nil
}
