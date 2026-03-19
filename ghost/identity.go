package ghost

import (
	"crypto/rand"

	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/libp2p/go-libp2p/core/crypto"
)

const keyName = "ghost.key"

func LoadOrCreateKey(store *storage.Storage) (priv crypto.PrivKey, err error) {
	if data, err := store.LoadData(keyName); err == nil { // key already generated and saved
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

	err = store.SaveData(keyName, data)

	return
}
