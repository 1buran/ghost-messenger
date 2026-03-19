package ghost

import (
	"crypto/rand"

	"github.com/libp2p/go-libp2p/core/crypto"
)

const keyName = "ghost.key"

func LoadOrCreateKey() (priv crypto.PrivKey, err error) {
	if data, err := LoadData(keyName); err == nil { // key already generated and saved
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

	err = SaveData(keyName, data)

	return
}
