package sdk

import (
	"log"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/storage/migrations"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
)

func LogInit(stage string) {
	log.Printf("⟨GHOST/SDK⟩ ✓ %s\n", stage)
}

func LogMsg(msg string) {
	log.Print("⟨GHOST/SDK⟩ ", msg)
}

func Init(storagePath string) (id string, h host.Host, roster *contacts.Service, store *storage.Storage, err error) {
	store, err = storage.InitStore(storagePath)
	if err != nil {
		return
	}
	LogInit("Storage initialized")

	migrations.Run(store, LogMsg, LogMsg)

	priv, err := node.LoadOrCreateKey(store)
	if err != nil {
		return
	}
	LogInit("Key loaded")

	rid, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		return
	}
	LogInit("Peer ID extracted")

	id = rid.String()

	roster = contacts.NewService(store)
	if err = roster.Load(); err != nil {
		return
	}
	LogInit("Roster loaded")

	h, err = node.NewHost(priv, true)
	if err != nil {
		return
	}
	LogInit("Node started")
	return
}
