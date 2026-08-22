package sdk

import (
	"context"
	"log"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/storage/migrations"
	"github.com/1buran/ghost-messenger/ghost/types"
)

func LogInit(stage string) {
	log.Printf("⟨GHOST/SDK⟩ ✓ %s\n", stage)
}

func LogMsg(msg string) {
	log.Print("⟨GHOST/SDK⟩ ", msg)
}

func Init(ctx context.Context, storagePath string) (id types.GhostID, priv crypto.PrivKey, h host.Host, roster *contacts.Service, store *storage.Storage, err error) {
	store, err = storage.InitStore(ctx, storagePath)
	if err != nil {
		return id, priv, h, roster, store, err
	}
	LogInit("Storage initialized")

	migrations.Run(store, LogMsg, LogMsg)

	priv, err = node.LoadOrCreateKey(store)
	if err != nil {
		return id, priv, h, roster, store, err
	}
	LogInit("Key loaded")

	rid, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		return id, priv, h, roster, store, err
	}
	LogInit("Peer ID extracted")

	id = store.GhostID(types.PeerID(rid.String()))

	roster = contacts.NewService(store)

	LogInit("Roster service initialized")

	h, err = node.NewHost(priv, true)
	if err != nil {
		// todo: close the already-opened store before returning, otherwise the
		// caller gets a leaked BadgerDB handle on the error path.
		return id, priv, h, roster, store, err
	}
	LogInit("Node started")
	return id, priv, h, roster, store, err
}
