package bot

import (
	"context"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/discovery/util"

	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/sdk"
)

func (b *Bot) StartSubscribersConnector() {
	sdk.LogInit("start subscribers connector")

	go func() {
		// note: do not use context timeout!
		// todo: context.Background is never cancelled, so this goroutine leaks
		// past bot shutdown; pass the bot ctx (or a derived ctx) here.
		ctx := context.Background()
		tag := "subscribers"
		for {
			// notify only subscribers
			peers, err := b.rt.FindPeers(ctx, b.room)
			if err != nil {
				Logf(tag, "find peers error: %s, sleep 10 seconds...", err)
				time.Sleep(10 * time.Second)
				continue
			}
			for p := range peers {
				// ignore self
				if p.ID == b.h.ID() {
					continue
				}

				// ignore already connected
				if b.h.Network().Connectedness(p.ID) == network.Connected {
					continue
				}

				if err := b.h.Connect(ctx, p); err != nil {
					Logf(tag, "✕ Connect to peer %s %q", p.ID, p.Addrs)
				} else {
					Logf(tag, "✓ Connect to peer %s %q", p.ID, p.Addrs)
				}
			}
			time.Sleep(time.Minute)
		}
	}()
}

func (b *Bot) KeepAnnouncing(ctx context.Context) {
	// todo: advertises only once; periodically re-advertise while the bot runs.
	sdk.LogInit(fmt.Sprintf("Bot %q entered to rooms: %q", b.name,
		[]string{node.GlobalRoom, b.room}))

	util.Advertise(ctx, b.rt, node.GlobalRoom)
	util.Advertise(ctx, b.rt, b.room)
}
