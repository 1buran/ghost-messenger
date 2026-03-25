package ghost

import (
	"github.com/1buran/ghost-messenger/ghost/contacts"
)

func BroadcastMeet(roster *contacts.Service, alias string) {
	roster.SetMeet(alias)
	roster.SetAlias(MyPeerID, alias)
	peers := GlobalHost.Network().Peers()
	for _, p := range peers {
		go SendMeet(alias, p.String())
	}
}
