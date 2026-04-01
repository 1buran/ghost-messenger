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

func logInit(stage string) {
	log.Printf("⟨GHOST/SDK⟩ ✓ %s\n", stage)
}

func logMsg(msg string) {
	log.Print("⟨GHOST/SDK⟩ ", msg)
}

func Init(storagePath string) (id string, h host.Host, roster *contacts.Service, store *storage.Storage, err error) {
	store, err = storage.InitStore(storagePath)
	if err != nil {
		return
	}
	logInit("Storage initialized")

	migrations.Run(store, logMsg, logMsg)

	priv, err := node.LoadOrCreateKey(store)
	if err != nil {
		return
	}
	logInit("Key loaded")

	rid, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		return
	}
	logInit("Peer ID extracted")

	id = rid.String()

	roster = contacts.NewService(store)
	if err = roster.Load(); err != nil {
		return
	}
	logInit("Roster loaded")

	h, err = node.NewHost(priv, true)
	if err != nil {
		return
	}
	logInit("Node started")
	return
}
