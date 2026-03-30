package sdk

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/dgraph-io/badger/v4"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
)

type Bot struct {
	id     string
	name   string
	h      host.Host
	roster *contacts.Service
	store  *storage.Storage
	im     chat.Service

	known    *regexp.Regexp
	handlers *Handlers
}

func NewBot(name, storagePath string) *Bot {
	b := &Bot{name: name}

	var err error
	if b.id, b.h, b.roster, b.store, err = Init(storagePath); err != nil {
		panic(err)
	}

	b.im = chat.NewService(b.id, b.name, node.NewP2PChannel(b.h), time.Minute)

	// basic functional:
	handlers := NewHandlers()
	handlers.Set("/meet", "update bot name in roster", b.Meet)
	handlers.Set("/subscribe", "subscribe on news", b.Subscribe)
	handlers.Set("/unsubscribe", "unsubscribe from newsletter", b.Unsubscribe)
	handlers.Set("/help", "list of commands", b.Help)
	handlers.SetReplyOn(protocol.GhostMessage_TEXT, b.OnMessage)
	b.handlers = handlers
	b.known = handlers.Regex()
	return b
}

func (b *Bot) SetCommand(cmd, desc string, action Action) {
	b.handlers.Set(cmd, desc, action)
	b.known = b.handlers.Regex()
}

func (b *Bot) SetReply(typ protocol.GhostMessage_Type, action Action) {
	b.handlers.SetReplyOn(typ, action)
}

func (b *Bot) Help(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)
	fmt.Fprintf(&buf, "Hello! I am %s Bot!\nAvailable commands:\n", b.name)
	for _, cmd := range b.handlers.AllCommands() {
		desc := b.handlers.Desc(cmd)
		fmt.Fprintf(&buf, "- %s %s\n", cmd, desc)
	}
	b.im.SendText(buf.String(), msg.SenderId)
}

func (b *Bot) Meet(msg *protocol.GhostMessage) {
	b.im.SendMeet(msg.SenderId, b.name)
}

func (b *Bot) Subscribe(msg *protocol.GhostMessage) {
	id := msg.SenderId
	short := contacts.PeerIDSuffix(id)
	alias := contacts.DefaultAlias(short)
	b.roster.SetAlias(id, alias)
	b.im.SendText("You have been subscribed, I'll inform you about news!", id)
}

func (b *Bot) Unsubscribe(msg *protocol.GhostMessage) {
	b.roster.Delete(msg.SenderId)
	b.im.SendText("You have been unsubscribed, I will not bother you anymore ;(",
		msg.SenderId)
}

func (b *Bot) SendMessage(to, msg string) {
	b.im.SendText(msg, to)
}

func (b *Bot) SendHTML(to, html string) {
	b.im.SendRawHTML(html, to)
}

func (b *Bot) OnMessage(msg *protocol.GhostMessage) {
	log.Printf("new message: %+v", msg)
}

func (b *Bot) listenSSEBus() {
	go func() {
		for msg := range sse.SSEMEssageBus {
			log.Printf("⟨GHOST/SSE⟩ %s", msg.String())
		}
	}()
}

func (b *Bot) handleStream(s network.Stream) {
	defer s.Close()

	msg, err := protocol.Read(s)
	if err != nil {
		log.Printf("read message from stream failed: %v", err)
		return
	}

	if msg.Type == protocol.GhostMessage_TEXT {
		cmd := b.handlers.Get(b.known.FindString(msg.Text))
		if cmd != nil {
			cmd(msg)
			return
		}
	}

	replyOn := b.handlers.GetReplyFor(msg.Type)
	if replyOn != nil {
		replyOn(msg)
	}
}

// Returns access to underlayed storage based on BadgerDB.
// Use it for bot needs: task queue, scrapped site results etc.
func (b *Bot) Database() *badger.DB { return b.store.Database() }

func (b *Bot) RunForever() {
	b.listenSSEBus()

	b.h.SetStreamHandler(protocol.BotID, b.handleStream)
	b.h.SetStreamHandler(protocol.StreamID, b.handleStream)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	node.Announce(ctx, b.h)
	log.Printf("🤖 Bot %q entered %s", b.name, node.GlobalRoom)
	select {}
}
