package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/1buran/ghost-messenger/ghost"
)

const (
	defaultStorage = ".ghost-messenger"
	envVarName     = "GHOST_MESSENGER_STORAGE_PATH"
)

func main() {
	var storagePath string
	home, _ := os.UserHomeDir()
	if sp, ok := os.LookupEnv(envVarName); ok {
		storagePath = filepath.Join(home, sp)
	} else {
		storagePath = filepath.Join(home, defaultStorage)
	}

	port := ghost.StartNode(storagePath)
	fmt.Printf("🚀 GHOST Web UI: http://127.0.0.1:%d\n", port)
	fmt.Printf("🪣 Storage: %s\n", storagePath)
	fmt.Printf("👻 PeerID: %s\n", ghost.GetPeerID())

	select {}
}
