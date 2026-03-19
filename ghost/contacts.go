package ghost

import (
	"fmt"
	"sync"

	"github.com/1buran/ghost-messenger/ghost/storage"
)

var (
	MyAlias  = "Anonymous Ghost"
	Contacts = make(map[string]string) // PeerID -> Alias
	stateMu  sync.RWMutex
)

func SetContactAlias(store *storage.Storage, id string, alias string) {
	stateMu.Lock()
	Contacts[id] = alias
	stateMu.Unlock()

	key := storage.StorageAliasKey(id)
	if err := store.SaveData(key, []byte(alias)); err != nil {
		fmt.Printf("GHOST: save alias to storage error: %s", err)
	}
}

func GetContactAlias(id string) string {
	stateMu.RLock()
	defer stateMu.RUnlock()

	if name, ok := Contacts[id]; ok {
		return name
	}
	return id[:8] // If there is no alias, return part of PeerID
}

func LoadContacts(store *storage.Storage) (err error) {
	stateMu.RLock()
	defer stateMu.RUnlock()

	Contacts, err = store.LoadPeerAliases()
	if err != nil {
		return err
	}
	return
}
