package bot

import (
	"context"
	"log/slog"
	"regexp"
	"time"

	"github.com/dgraph-io/badger/v4"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"

	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/core"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sdk"
	"github.com/1buran/ghost-messenger/ghost/sdk/bot/handlers"
	"github.com/1buran/ghost-messenger/ghost/sdk/bot/news"
	"github.com/1buran/ghost-messenger/ghost/sdk/bot/pusher"
	"github.com/1buran/ghost-messenger/ghost/sdk/bot/subscriptions"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/1buran/ghost-messenger/ghost/types"
)

const (
	roomPrefix = "ghost-room-bot-"
)

// component identifies the bot package in structured logs.
const component = "bot"

// logger is the package logger, scoped with the component attribute. It is
// built once instead of on every call, which would clone the handler each time.
var logger = slog.Default().With("component", component)

type Bot struct {
	id       types.GhostID
	name     string
	room     string
	h        host.Host
	roster   sdk.Roster
	store    sdk.Store
	im       chat.Service
	bus      *sse.Bus
	dispatch *core.Dispatcher
	rt       *routing.RoutingDiscovery
	kdht     *dht.IpfsDHT

	known    *regexp.Regexp
	handlers *handlers.Handlers

	// options
	newsEnabled, connectSubscribers bool

	news   *news.Service
	pusher *pusher.Service
	subs   *subscriptions.Service
}

func NewBot(ctx context.Context, name, storagePath string) *Bot {
	b := &Bot{name: name, room: roomPrefix + name}

	var err error
	var privKey crypto.PrivKey
	if b.id, privKey, b.h, b.roster, b.store, err = sdk.Init(ctx, storagePath); err != nil {
		// todo: don't panic in an SDK constructor; return (*Bot, error) instead.
		panic(err)
	}

	b.dispatch = core.NewDispatcher()
	b.dispatch.RegisterConsumer(&sse.SSEMessage{})
	b.dispatch.RegisterConsumer(sse.NewNoticeModel())
	go b.dispatch.Run(ctx)
	b.bus = sse.NewBus(b.dispatch)

	b.im = chat.NewService(b.id, b.name, node.NewP2PChannel(b.h, privKey), b.roster, time.Minute, b.bus)

	// basic commands:
	handlers := handlers.NewHandlers()
	handlers.Set("/update", "update bot spec", "", b.Meet)
	handlers.Set("/subscribe", "subscribe to list of topics", "topics", b.Subscribe)
	handlers.Set("/unsubscribe", "unsubscribe from topics", "topics", b.Unsubscribe)
	handlers.Set("/subscriptions", "list of subscriptions", "", b.Subscriptions)
	handlers.Set("/help", "list of commands", "", b.Help)
	handlers.Set("/stop", "stop the bot", "", b.Stop)

	// handle message types:
	handlers.SetReplyOn(protocol.GhostMessage_TEXT, b.OnMessage)
	handlers.SetReplyOn(protocol.GhostMessage_ACK, b.OnAck)

	b.handlers = handlers
	b.known = handlers.Regex()

	// functionality:
	b.subs = subscriptions.NewService(b.store)
	b.pusher = pusher.NewService(b.store)
	b.news = news.NewService(b.store, b.subs, b.im, b.pusher)

	return b
}

// SetCommand registers a bot command handler.
func (b *Bot) SetCommand(cmd, desc, arg string, action handlers.Action) {
	b.handlers.Set(cmd, desc, arg, action)
	b.known = b.handlers.Regex()
}

func (b *Bot) SetReply(typ protocol.GhostMessage_Type, action handlers.Action) {
	b.handlers.SetReplyOn(typ, action)
}

func (b *Bot) OnMessage(msg *protocol.GhostMessage) {
	logger.Debug("unhandled message", "message", msg)
}

func (b *Bot) listenSSEBus() {
	go func() {
		for msg := range sse.SSEMEssageBus {
			logger.Debug("sse message", "message", string(msg.Bytes()))
		}
	}()
}

func (b *Bot) handlersTemplateContext() []map[string]string {
	all := b.handlers.AllCommands()
	info := make([]map[string]string, 0, len(all))
	for _, cmd := range all {
		info = append(info,
			map[string]string{"Cmd": cmd, "Arg": b.handlers.Arg(cmd),
				"Desc": b.handlers.Desc(cmd)})
	}
	return info
}

func (b *Bot) handleStream(s network.Stream) {
	defer func() { _ = s.Close() }()

	peerID := s.Conn().RemotePeer()
	msg, err := protocol.Read(s, peerID, b.roster.PeerAddressMatch)
	if err != nil {
		logger.Error("✕ failed to read message from stream", "error", err)
		return
	}

	if msg.GetType() == protocol.GhostMessage_TEXT {
		// check for special start/stop bot commands,
		// /start command is oneshot cmd, it rende in menu on frontend only
		// when the client doesn't have spec or the spec is empty
		// /stop command remove the user from roster and send to him/her unsubscribe message,
		// the user client handle protocol.GhostMessage_UNSUBSCRIBE internally:
		// exit from the bot room, delete bot spec etc.
		// Stop command is always listed in bot menu like other regular commands.
		if msg.GetText() == "/start" {
			_ = b.roster.Add(types.PeerID(peerID.String()), false)
			b.Meet(msg)
		}

		// check for known commands:
		cmd := b.handlers.Get(b.known.FindString(msg.GetText()))
		if cmd != nil {
			cmd(msg)
			return
		}
	}

	// handle other type of messages:
	replyOn := b.handlers.GetReplyFor(msg.GetType())
	if replyOn != nil {
		replyOn(msg)
	}
}

// Database returns the underlying BadgerDB storage.
// Use it for bot needs: task queues, scraped site results, etc.
func (b *Bot) Database() *badger.DB { return b.store.Database() }

func (b *Bot) RunForever(ctx context.Context) {
	b.listenSSEBus()

	b.h.SetStreamHandler(protocol.BotID, b.handleStream)
	b.h.SetStreamHandler(protocol.StreamID, b.handleStream)

	b.kdht, b.rt = node.Announce(ctx, b.h, b.dispatch)
	// todo: Announce may return nil rt on DHT init failure; nil-check before
	// KeepAnnouncing/StartSubscribersConnector or they will panic.

	b.KeepAnnouncing(ctx)

	if b.connectSubscribers {
		b.StartSubscribersConnector()
	}
	if b.newsEnabled {
		b.StartNews()
	}

	<-ctx.Done()
	logger.Info("context done, stopping")
	_ = b.h.Close()
	_ = b.store.Close()
}

// OnAck handles incoming Ack messages.
// The bot does not care about read confirmations except when tracking
// the progress of read news.
func (b *Bot) OnAck(msg *protocol.GhostMessage) {

	logger.Debug("ack received", "message", msg)

	// Ack on subscribe: // todo: change this to /start
	if user, err := b.subs.SubscribeConfirmation(msg.GetText()); err == nil {
		_, _ = b.im.SendText("You have been subscribed, I'll inform you about news!", user)
		return
	}

	// Ack on unsubscribe: // todo: change this to /stop
	if user, err := b.subs.UnsubscribeConfirmation(msg.GetText()); err == nil {
		_, _ = b.im.SendText("You have been unsubscribed, I will not bother you anymore ;(", user)
		return
	}

	// Ack on push:
	b.pusher.AckProcessing(msg.GetText())
}

func (b *Bot) WithNews() *Bot {
	b.newsEnabled = true
	return b
}

func (b *Bot) WithConnectSubscribers() *Bot {
	b.connectSubscribers = true
	return b
}

func (b *Bot) StartNews() {
	logger.Info("✓ starting news")

	go func() {
		for {
			// notify only subscribers
			for contact := range b.roster.All() {
				logger.Debug("loop over roster", "contact", contact.ID)
				// note: use peer.Decode instead of simple wrapping peer.ID(id)!
				p, err := peer.Decode(string(b.roster.PeerID(contact.ID)))
				if err != nil {
					logger.Error("✕ failed to decode peer id", "contact", contact.ID, "error", err)
				}
				if b.h.Network().Connectedness(p) == network.Connected {
					logger.Debug("peer connected, pushing news", "contact", contact.ID)
					// todo: one goroutine per connected peer per minute with no
					// concurrency limit and no ctx cancellation; add a semaphore
					// and make the loop stop on ctx.Done().
					go b.news.Fetch(contact.ID)
				}
			}
			time.Sleep(time.Minute) // todo: not interruptible by ctx
		}
	}()
}

// PublishNews saves news to the database and returns its event ID.
// Other goroutines may fetch the news later (see FetchNews) and send it to users.
func (b *Bot) PublishNews(topic string, content []byte, html bool) (string, error) {
	return b.news.Publish(topic, content, html)
}

// PublishNewsWithTTL saves news with a time-to-live and returns its event ID.
// A good default TTL is 30 days; keeping all news forever wastes storage space.
func (b *Bot) PublishNewsWithTTL(topic string, content []byte, html bool, ttl time.Duration) (id string, err error) {
	return b.news.PublishWithTTL(topic, content, html, ttl)
}
