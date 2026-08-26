package node

import (
	"crypto/rand"

	"github.com/dgraph-io/badger/v4"
	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
)

const keyName = "ghost.key"

// keyStore is the only storage capability LoadOrCreateKey needs.
type keyStore interface {
	Database() *badger.DB
}

func LoadOrCreateKey(store keyStore) (priv crypto.PrivKey, err error) {
	// todo: distinguish badger.ErrKeyNotFound from other read errors. A corrupted
	// DB or a read failure currently falls through and silently generates a new
	// identity, so the node loses its old peer ID (and contacts lose it too).
	// todo: the private key is stored unencrypted in BadgerDB; consider
	// encrypting it at rest (Android Keystore/encrypted storage).
	if data, err := dbutil.Load(store.Database(), keyName); err == nil { // key already generated and saved
		return crypto.UnmarshalPrivateKey(data)
	}

	// generate a new one (Ed25519)
	priv, _, err = crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		return
	}

	var data []byte
	data, err = crypto.MarshalPrivateKey(priv)
	if err != nil {
		return
	}

	err = dbutil.Save(store.Database(), keyName, data)

	return
}
