package bot

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
	"github.com/1buran/ghost-messenger/ghost/storage/events"

	"github.com/dgraph-io/badger/v4"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
	"github.com/libp2p/go-libp2p/p2p/discovery/util"

	"github.com/1buran/ghost-messenger/ghost/sdk"
	"github.com/1buran/ghost-messenger/ghost/sdk/bot/handlers"
)

const (
	pushPrefix = "push:" // user pushes
	readPrefix = "read:" // user reads

	subscriptionsPrefix = "subscriptions:" // follow topics

	newsHTMLPrefix = "news:html:" // user news in html format
	newsTextPrefix = "news:text:" // user news in text format

	subscribePrefix   = "sub:"
	unsubscribePrefix = "uns:"

	roomPrefix = "ghost-room-bot-"
)

func Log(tag, format string, data ...any) {
	log.Printf(fmt.Sprintf("⧼%s⧽ %s", tag, format), data...)
}

type Bot struct {
	id     string
	name   string
	room   string
	h      host.Host
	roster *contacts.Service
	store  *storage.Storage
	im     chat.Service
	rt     *routing.RoutingDiscovery
	kdht   *dht.IpfsDHT

	known    *regexp.Regexp
	handlers *handlers.Handlers

	// options
	newsEnabled, connectSubscribers bool

	stopAnnounce context.CancelFunc
}

func NewBot(name, storagePath string) *Bot {
	b := &Bot{name: name, room: roomPrefix + name}

	var err error
	if b.id, b.h, b.roster, b.store, err = sdk.Init(storagePath); err != nil {
		panic(err)
	}

	b.im = chat.NewService(b.id, b.name, node.NewP2PChannel(b.h), time.Minute)

	// basic functionality:
	handlers := handlers.NewHandlers()
	handlers.Set("/update", "update bot spec", "", b.HandleMeet)
	handlers.Set("/subscribe", "subscribe to list of topics", "topics", b.HandleSubscribe)
	handlers.Set("/unsubscribe", "unsubscribe from topics", "topics", b.HandleUnsubscribe)
	handlers.Set("/subscriptions", "list of subscriptions", "", b.HandleSubscriptions)
	handlers.Set("/help", "list of commands", "", b.HandleHelp)
	handlers.Set("/stop", "stop the bot", "", b.HandleStop)

	// handle message types:
	handlers.SetReplyOn(protocol.GhostMessage_TEXT, b.OnMessage)
	handlers.SetReplyOn(protocol.GhostMessage_ACK, b.OnAck)

	b.handlers = handlers
	b.known = handlers.Regex()
	return b
}

func (b *Bot) SetCommand(cmd, desc, arg string, action handlers.Action) {
	b.handlers.Set(cmd, desc, arg, action)
	b.known = b.handlers.Regex()
}

func (b *Bot) SetReply(typ protocol.GhostMessage_Type, action handlers.Action) {
	b.handlers.SetReplyOn(typ, action)
}

func (b *Bot) HandleHelp(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)

	Templates.ExecuteTemplate(&buf, "help.txt",
		map[string]any{"Name": b.name, "Commands": b.handlersTemplateContext()})

	b.im.SendText(buf.String(), msg.SenderId, "", "")
}

func (b *Bot) HandleMeet(msg *protocol.GhostMessage) {
	b.im.SendMeet(msg.SenderId, b.name)
	b.SendManifest(msg.SenderId)
}

func (b *Bot) UserSubscriptions(peerID string) (subscriptions [][]byte, err error) {
	me := []byte(subscriptionsPrefix + peerID + ":")
	add := func(key []byte) bool {
		if topic, ok := bytes.CutPrefix(key, me); ok {
			subscriptions = append(subscriptions, topic)
		}
		return true
	}

	err = dbutil.Scan(b.store.Database(), []byte(subscriptionsPrefix), add)
	return
}

func (b *Bot) HandleSubscriptions(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)

	subscriptions, err := b.UserSubscriptions(msg.SenderId)
	if err != nil {
		log.Println(err)
		return
	}

	buf.WriteString("My subscriptions:\n")
	for _, s := range subscriptions {
		fmt.Fprintf(&buf, "- %s\n", s)
	}

	b.im.SendText(buf.String(), msg.SenderId, "", "")
}

func (b *Bot) HandleSubscribe(msg *protocol.GhostMessage) {
	id := msg.SenderId

	// 1. Check whether this is a new subscriber and save it to roster if it is:
	if _, ok := b.roster.Alias(id); !ok {
		short := contacts.PeerIDSuffix(id)
		alias := contacts.DefaultAlias(short)
		b.roster.SetAlias(id, alias)
		// prevent load spam the new subscribers, do not sent them all news from db:
		if err := dbutil.Save(b.store.Database(),
			readPrefix+id, []byte(events.GenerateID())); err != nil {
			log.Println(err)
		}
		subID := b.im.SendSubscribe(id, b.room)
		if err := dbutil.Save(b.store.Database(), subscribePrefix+subID, []byte(id)); err != nil {
			log.Println(err)
		}
	}

	// 2. Extract topics from message:
	topics, ok := strings.CutPrefix(msg.Text, "/subscribe")
	if !ok {
		return
	}

	for topic := range strings.SplitSeq(topics, " ") {
		topic = strings.TrimSpace(topic)

		if topic == "" {
			continue // todo: think about wildcard case "*"
		}

		// 3. Save user subscription on topic:
		key := subscriptionsPrefix + id + ":" + topic // follow:123Qs...:breaking news!
		if err := dbutil.Save(b.store.Database(), key, []byte("1")); err != nil {
			log.Println(err)
		} else {
			b.SendMessage(msg.SenderId,
				fmt.Sprintf("You have been subscribed to topic %q!", topic))
		}
	}
}

func (b *Bot) HandleUnsubscribe(msg *protocol.GhostMessage) {
	// 1. Check if the user exists in bot roster:
	id := msg.SenderId
	if _, ok := b.roster.Alias(id); !ok {
		return
	}

	// 2. Extract topics from message:
	topics, ok := strings.CutPrefix(msg.Text, "/unsubscribe")
	if !ok {
		return
	}

	for topic := range strings.SplitSeq(topics, " ") {
		topic = strings.TrimSpace(topic)

		if topic == "" {
			continue // todo: think about wildcard case "*"
		}

		// 3. Delete subscription on topic:
		key := subscriptionsPrefix + id + ":" + topic // follow:123Qs...:breaking news!
		if err := dbutil.Delete(b.store.Database(), key); err != nil {
			log.Println(err)
			return
		} else {
			b.SendMessage(msg.SenderId,
				fmt.Sprintf("You have been unsubscribed from topic %q!", topic))
		}
	}
}

func (b *Bot) HandleStop(msg *protocol.GhostMessage) {
	id := msg.SenderId
	b.roster.Delete(id)
	dbutil.DeleteAll(b.store.Database(), []byte(subscriptionsPrefix+id))
	unsID := b.im.SendUnsubscribe(id, b.room)
	if err := dbutil.Save(b.store.Database(), unsubscribePrefix+unsID, []byte(id)); err != nil {
		log.Println(err)
	}
}

func (b *Bot) SendMessage(to, msg string) {
	b.im.SendText(msg, to, "", "")
}

func (b *Bot) SendHTML(to, html string) {
	b.im.SendRawHTML(html, to, "", "")
}

func (b *Bot) SendAck(to, msgID string) {
	b.im.SendAck(to, msgID)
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

func (b *Bot) SendManifest(to string) {
	var manifest bytes.Buffer
	manifest.Grow(512)

	Templates.ExecuteTemplate(&manifest, "commands.txt", b.handlersTemplateContext())

	encoded := base64.StdEncoding.EncodeToString(manifest.Bytes())
	msg := protocol.NewTextMessage(b.id, protocol.GhostMessage_SPEC, encoded)
	b.im.Send(msg, to)
	Log("Spec", "Sent (Base64) to %s", to)
}

func (b *Bot) OnMessage(msg *protocol.GhostMessage) {
	Log("Unhandled Message", "%+v", msg)
}

func (b *Bot) listenSSEBus() {
	go func() {
		for msg := range sse.SSEMEssageBus {
			Log("SSE", "%s", msg.Bytes())
		}
	}()
}

func (b *Bot) handleStream(s network.Stream) {
	defer s.Close()

	msg, err := protocol.Read(s)
	if err != nil {
		Log("ERR", "read message from stream failed: %v", err)
		return
	}

	if msg.Type == protocol.GhostMessage_TEXT {
		// check for special start/stop bot commands,
		// /start command is oneshot cmd, it renedered in menu on frontend only
		// when the client doesn't have spec or the spec is empty
		// /stop command remove the user from roster and send to him/her unsubscribe message,
		// the user client handle protocol.GhostMessage_UNSUBSCRIBE internally:
		// exit from the bot room, delete bot spec etc.
		// Stop command is always listed in bot menu like other regular commands.
		if msg.Text == "/start" {
			b.HandleMeet(msg)
		}

		// check for known commands:
		cmd := b.handlers.Get(b.known.FindString(msg.Text))
		if cmd != nil {
			cmd(msg)
			return
		}
	}

	// handle other type of messages:
	replyOn := b.handlers.GetReplyFor(msg.Type)
	if replyOn != nil {
		replyOn(msg)
	}
}

// Returns access to underlayed storage based on BadgerDB.
// Use it for bot needs: task queue, scrapped site results etc.
func (b *Bot) Database() *badger.DB { return b.store.Database() }

func (b *Bot) RunForever(ctx context.Context) {
	b.listenSSEBus()

	b.h.SetStreamHandler(protocol.BotID, b.handleStream)
	b.h.SetStreamHandler(protocol.StreamID, b.handleStream)

	b.kdht, b.rt = node.Announce(ctx, b.h)

	b.KeepAnnouncing()

	// optional features:
	if b.connectSubscribers {
		b.StartSubscribersConnector()
	}
	if b.newsEnabled {
		b.StartNews()
	}

	<-ctx.Done()
	Log("runtime", "ctx is dome, stopping...", nil)
	if b.stopAnnounce != nil {
		b.stopAnnounce()
	}
}

// eventID - this is what return store.TrackEvent
func (b *Bot) trackPush(msgID, eventID, peerID string) error {
	key := pushPrefix + msgID
	val := eventID + ":" + peerID
	Log("track push", "key: %s, val: %q", key, val)
	return dbutil.SaveWithTTL(b.store.Database(), key, []byte(val), 5*time.Minute)
}

// Default handler of Ack messages.
// The bot don't care about read confirmation/acknowloedge,
// except the key when that is really needed, for example track the progress of read news.
func (b *Bot) OnAck(msg *protocol.GhostMessage) {

	Log("ACK", "%v", msg)

	// Ack on subscribe: // todo: change this to /start
	if data, err := dbutil.Load(b.store.Database(), subscribePrefix+msg.Text); err == nil {
		b.im.SendText("You have been subscribed, I'll inform you about news!",
			string(data), "", "")
		return
	}

	// Ack on unsubscribe: // todo: change this to /stop
	if data, err := dbutil.Load(b.store.Database(), unsubscribePrefix+msg.Text); err == nil {
		b.im.SendText("You have been unsubscribed, I will not bother you anymore ;(",
			string(data), "", "")
		return
	}

	// Ack on push:
	tag := "ACK processing"
	if err := b.store.Database().Update(func(txn *badger.Txn) error {
		key := []byte(pushPrefix + msg.Text)
		item, err := txn.Get(key)
		if err != nil {
			if err == badger.ErrKeyNotFound {
				return nil // this was an Ack on other message, not news push
			}
			return err
		}

		Log(tag, "key found: %s", key)

		val, _ := item.ValueCopy(nil)
		parts := bytes.Split(val, []byte(":"))
		if len(parts) != 2 { // ubknown format, ignore
			return fmt.Errorf("invalid data format, want: %q, got: %s", "eventID:peerID", val)
		}

		eventID, peerID := parts[0], parts[1]
		k := append([]byte(readPrefix), peerID...)

		Log(tag, "update read cursor position: set %s = %s", k, eventID)
		if err := txn.Set(k, eventID); err != nil {
			return err
		}
		Log(tag, "delete key: %s", key)
		txn.Delete(key)
		return nil
	}); err != nil {
		Log(tag, "error: %v", err)
	}
}

func newsPrefix(html bool) string {
	if html {
		return newsHTMLPrefix
	}
	return newsTextPrefix
}

// Publish news.
// The process of publishing is intended simple: save the news to database and forget,
// other separate goroutines may fetch the news from database (see FetchNews)
// and send them to users.
func (b *Bot) NewsPublish(topic string, content []byte, html bool) (string, error) {
	return b.store.TrackEvent(newsPrefix(html), topic+":", content)
}

// Publish news with TTL.
// Rationale: usually the keeping of all news forever no needed, it is wasted space resource,
// good value for TTL is 30 days.
func (b *Bot) NewsPublishWithTTL(topic string, content []byte, html bool, ttl time.Duration) (id string, err error) {
	return b.store.TrackEventWithTTL(newsPrefix(html), topic+":", content, ttl)
}

// FetchNews fetches personal news stream.
func (b *Bot) FetchNews(peerID string) {
	tag := "fetch news"
	Log(tag, "peer: %s", peerID)

	cursorPos, err := dbutil.Load(b.store.Database(), readPrefix+peerID)
	if err != nil && err != badger.ErrKeyNotFound {
		Log("ERR", "%v", err)
	}
	Log(tag, "cursorPos: %s", cursorPos)

	topics, err := b.UserSubscriptions(peerID)
	if err != nil {
		Log("ERR", "get user subcsriptions failed: %v", err)
	}

	htmPrefix := []byte(newsHTMLPrefix)
	txtPrefix := []byte(newsTextPrefix)

	stopper := func(limit int) func() bool {
		var n int
		return func() bool {
			n++
			if n > limit {
				return false
			}
			return true
		}
	}

	for _, topic := range topics {
		tag := append(topic, []byte(":")...)
		stophtm := stopper(5) // do not spam users: end maximum 5 html messages in minute
		b.store.IterEvents(htmPrefix, tag, cursorPos, func(eventID []byte, data []byte) bool {
			log.Printf("iter events %s", eventID)
			safeText := htmlpart.ForceOneLine(data)
			msg := protocol.NewTextMessage(b.id, protocol.GhostMessage_HTML, string(safeText))
			if err := b.im.Send(msg, peerID); err != nil {
				Log("ERR", "%v", err)
				return false
			}
			if err := b.trackPush(msg.Id, string(eventID), peerID); err != nil {
				Log("ERR", "%v", err)
			}
			return stophtm()
		})

		stoptxt := stopper(5) // do not spam users: end maximum 5 text messages in minute
		b.store.IterEvents(txtPrefix, tag, cursorPos, func(eventID []byte, data []byte) bool {
			safeText := strings.ReplaceAll(string(data), "\n", "<br>")
			msg := protocol.NewTextMessage(b.id, protocol.GhostMessage_TEXT, safeText)
			if err := b.im.Send(msg, peerID); err != nil {
				Log("ERR", "%v", err)
				return false
			}
			if err := b.trackPush(msg.Id, string(eventID), peerID); err != nil {
				Log("ERR", "%v", err)
			}
			return stoptxt()
		})
	}
}

func (b *Bot) StartSubscribersConnector() {
	sdk.LogInit("start subscribers connector")

	go func() {
		// note: do not use context timeout!
		ctx := context.Background()
		tag := "subscribers"
		for {
			// notify only subscribers
			peers, err := b.rt.FindPeers(ctx, b.room)
			if err != nil {
				Log(tag, "find peers error: %s, sleep 10 seconds...", err)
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
					Log(tag, "✕ Connect to peer %s %q", p.ID, p.Addrs)
				} else {
					Log(tag, "✓ Connect to peer %s %q", p.ID, p.Addrs)
				}
			}
			time.Sleep(time.Minute)
		}
	}()
}

func (b *Bot) StartNews() {
	tag := "start news"
	sdk.LogInit(tag)
	go func() {
		for {
			// notify only subscribers
			for contact := range b.roster.All() {
				Log(tag, "loop over roster: %s", contact.ID)
				// note: use peer.Decode instead of simple wrapping peer.ID(id)!
				p, err := peer.Decode(contact.ID)
				if err != nil {
					log.Println(err)
				}
				if b.h.Network().Connectedness(p) == network.Connected {
					Log(tag, "peer %s connected, push news", contact.ID)
					go b.FetchNews(contact.ID)
				}
			}
			time.Sleep(time.Minute)
		}
	}()
}

func (b *Bot) KeepAnnouncing() {
	var ctx context.Context
	ctx, b.stopAnnounce = context.WithCancel(context.Background())

	sdk.LogInit(fmt.Sprintf("Bot %q entered to rooms: %q", b.name,
		[]string{node.GlobalRoom, b.room}))

	util.Advertise(ctx, b.rt, node.GlobalRoom)
	util.Advertise(ctx, b.rt, b.room)
}

func (b *Bot) WithNews() *Bot {
	b.newsEnabled = true
	return b
}

func (b *Bot) WithConnectSubscribers() *Bot {
	b.connectSubscribers = true
	return b
}
