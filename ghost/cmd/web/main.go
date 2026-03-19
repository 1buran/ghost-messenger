package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/1buran/ghost-messenger/ghost"
)

func main() {
	home, _ := os.UserHomeDir()
	storagePath := filepath.Join(home, ".ghost-messenger")

	port := ghost.StartNode(storagePath)
	fmt.Printf("🚀 GHOST Web UI: http://127.0.0.1:%d\n", port)
	fmt.Printf("🪣 Storage: %s\n", storagePath)
	fmt.Printf("👻 PeerID: %s\n", ghost.GetPeerID())

	select {}
}
