package ghost

import "sync"

var (
	MyAlias  = "Anonymous Ghost"
	Contacts = make(map[string]string) // PeerID -> Alias
	stateMu  sync.RWMutex
)

func SetContactAlias(id string, alias string) {
	stateMu.Lock()
	defer stateMu.Unlock()

	Contacts[id] = alias
}

func GetContactAlias(id string) string {
	stateMu.RLock()
	defer stateMu.RUnlock()

	if name, ok := Contacts[id]; ok {
		return name
	}
	return id[:8] // If there is no alias, return part of PeerID
}
