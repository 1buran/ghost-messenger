package ghost

func BroadcastMeet(newAlias string) {
	MyAlias = newAlias // todo: make update is in more clean way
	peers := GlobalHost.Network().Peers()
	for _, p := range peers {
		go SendMeet(newAlias, p.String())
	}
}
