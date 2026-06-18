package node

import (
	"crypto/rand"

	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"

	"github.com/libp2p/go-libp2p/core/crypto"
)

const keyName = "ghost.key"

func LoadOrCreateKey(store *storage.Storage) (priv crypto.PrivKey, err error) {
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
