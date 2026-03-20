package ghost

import (
	"github.com/1buran/ghost-messenger/ghost/contacts"
)

func BroadcastMeet(roster *contacts.Service, alias string) {
	MyAlias = alias // todo: make update is in more clean way
	roster.SetAlias(MyPeerID, MyAlias)
	peers := GlobalHost.Network().Peers()
	for _, p := range peers {
		go SendMeet(alias, p.String())
	}
}
