package main

import (
	"fmt"

	"github.com/1buran/ghost-messenger/ghost"
)

func main() {
	port := ghost.StartNode()
	fmt.Printf("🚀 GHOST Web UI: http://127.0.0.1:%d\n", port)
	fmt.Printf("👻 PeerID: %s\n", ghost.GetPeerID())

	select {}
}
