package ghost

import "github.com/1buran/ghost-messenger/ghost/storage"

func BroadcastMeet(store *storage.Storage, newAlias string) {
	MyAlias = newAlias // todo: make update is in more clean way
	SetContactAlias(store, MyPeerID, MyAlias)
	peers := GlobalHost.Network().Peers()
	for _, p := range peers {
		go SendMeet(newAlias, p.String())
	}
}
