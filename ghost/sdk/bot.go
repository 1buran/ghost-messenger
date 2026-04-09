package sdk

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
	"github.com/dgraph-io/badger/v4"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
	"github.com/libp2p/go-libp2p/p2p/discovery/util"
)

const (
	pushPrefix = "push:" // user pushes
	readPrefix = "read:" // user reads

	newsHTMLPrefix = "news:html:" // user news in html format
	newsTextPrefix = "news:text:" // user news in text format

	subscribePrefix   = "sub:"
	unsubscribePrefix = "uns:"

	topicPrefix = "ghost-room-bot-"
)

type Bot struct {
	id     string
	name   string
	topic  string
	h      host.Host
	roster *contacts.Service
	store  *storage.Storage
	im     chat.Service
	rt     *routing.RoutingDiscovery
	kdht   *dht.IpfsDHT

	known    *regexp.Regexp
	handlers *Handlers

	// options
	newsEnabled, connectSubscribers bool
}

func NewBot(name, storagePath string) *Bot {
	b := &Bot{name: name, topic: topicPrefix + name}

	var err error
	if b.id, b.h, b.roster, b.store, err = Init(storagePath); err != nil {
		panic(err)
	}

	b.im = chat.NewService(b.id, b.name, node.NewP2PChannel(b.h), time.Minute)

	// basic functional:
	handlers := NewHandlers()
	handlers.Set("/update", "update bot spec", "", b.Meet)
	handlers.Set("/subscribe", "subscribe on news", "", b.Subscribe)
	handlers.Set("/unsubscribe", "unsubscribe from newsletter", "", b.Unsubscribe)
	handlers.Set("/help", "list of commands", "", b.Help)
	handlers.SetReplyOn(protocol.GhostMessage_TEXT, b.OnMessage)
	handlers.SetReplyOn(protocol.GhostMessage_ACK, b.OnAck)
	b.handlers = handlers
	b.known = handlers.Regex()
	return b
}

func (b *Bot) SetCommand(cmd, desc, arg string, action Action) {
	b.handlers.Set(cmd, desc, arg, action)
	b.known = b.handlers.Regex()
}

func (b *Bot) SetReply(typ protocol.GhostMessage_Type, action Action) {
	b.handlers.SetReplyOn(typ, action)
}

func (b *Bot) Help(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)

	Templates.ExecuteTemplate(&buf, "help.txt",
		map[string]any{"Name": b.name, "Commands": b.handlersTemplateContext()})

	b.im.SendText(buf.String(), msg.SenderId, "", "")
}

func (b *Bot) Meet(msg *protocol.GhostMessage) {
	b.im.SendMeet(msg.SenderId, b.name)
	b.SendManifest(msg.SenderId)
}

func (b *Bot) Subscribe(msg *protocol.GhostMessage) {
	id := msg.SenderId
	short := contacts.PeerIDSuffix(id)
	alias := contacts.DefaultAlias(short)
	b.roster.SetAlias(id, alias)
	// prevent load spam the new subscribers, do not sent them all news from db:
	if err := b.store.SaveData(readPrefix+id, []byte(storage.GenerateEventID())); err != nil {
		log.Println(err)
	}
	subID := b.im.SendSubscribe(id, b.topic)
	if err := b.store.SaveData(subscribePrefix+subID, []byte(id)); err != nil {
		log.Println(err)
	}
}

func (b *Bot) Unsubscribe(msg *protocol.GhostMessage) {
	id := msg.SenderId
	b.roster.Delete(id)
	unsID := b.im.SendUnsubscribe(id, b.topic)
	if err := b.store.SaveData(unsubscribePrefix+unsID, []byte(id)); err != nil {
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
	log.Printf("⧼Spec⧽ Sent (Base64) to %s", to)
}

func (b *Bot) OnMessage(msg *protocol.GhostMessage) {
	log.Printf("recv message: %+v", msg)
}

func (b *Bot) listenSSEBus() {
	go func() {
		for msg := range sse.SSEMEssageBus {
			log.Printf("⧼SSE⧽ %s", msg.Bytes())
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
		// check start bot command,
		// that command not in list of handlers cos this is oneshot cmd,
		// it renedered in menu on frontend only when the client doesnt have spec
		// or the spec is empty.
		if msg.Text == "/start" {
			b.Meet(msg)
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

func (b *Bot) RunForever() {
	b.listenSSEBus()

	b.h.SetStreamHandler(protocol.BotID, b.handleStream)
	b.h.SetStreamHandler(protocol.StreamID, b.handleStream)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	b.kdht, b.rt = node.Announce(ctx, b.h)

	b.KeepAnnouncing()

	// optional features:
	if b.connectSubscribers {
		b.StartSubscribersConnector()
	}
	if b.newsEnabled {
		b.StartNews()
	}

	select {}
}

// eventID - this is what return store.TrackEvent
func (b *Bot) trackPush(msgID, eventID, peerID string) error {
	key := pushPrefix + msgID
	val := eventID + ":" + peerID
	log.Printf("⧼tack push⧽ key: %s, val: %q", key, val)
	return b.store.SaveDataWithTTL(key, []byte(val), 5*time.Minute)
}

// Default handler of Ack messages.
// The bot don't care about read confirmation/acknowloedge,
// except the key when that is really needed, for example track the progress of read news.
func (b *Bot) OnAck(msg *protocol.GhostMessage) {

	log.Printf("⧼ACK message⧽ %v", msg)

	// Ack on subscribe:
	if data, err := b.store.LoadData(subscribePrefix + msg.Text); err == nil {
		b.im.SendText("You have been subscribed, I'll inform you about news!",
			string(data), "", "")
		return
	}

	// Ack on unsubscribe:
	if data, err := b.store.LoadData(unsubscribePrefix + msg.Text); err == nil {
		b.im.SendText("You have been unsubscribed, I will not bother you anymore ;(",
			string(data), "", "")
		return
	}

	// Ack on push:
	if err := b.store.Database().Update(func(txn *badger.Txn) error {
		key := []byte(pushPrefix + msg.Text)
		item, err := txn.Get(key)
		if err != nil {
			if err == badger.ErrKeyNotFound {
				return nil // this was an Ack on other message, not news push
			}
			return err
		}

		log.Printf("⧼ACK processing⧽ key found: %s", key)

		val, _ := item.ValueCopy(nil)
		parts := bytes.Split(val, []byte(":"))
		if len(parts) != 2 { // ubknown format, ignore
			return fmt.Errorf("invalid data format, want: %q, got: %s", "eventID:peerID", val)
		}

		eventID, peerID := parts[0], parts[1]
		k := append([]byte(readPrefix), peerID...)

		log.Printf("⧼ACK processing⧽ update read cursor: %s", k)
		if err := txn.Set(k, eventID); err != nil {
			return err
		}
		log.Printf("⧼ACK processing⧽ delete key: %s", key)
		txn.Delete(key)
		return nil
	}); err != nil {
		log.Printf("⧼ACK processing⧽ error: %v", err)
	}
}

// Publish news.
// The process of publishing is intended simple: save the news to database and forget,
// other separate goroutines may fetch the news from database (see FetchNews)
// and send them to users.
func (b *Bot) NewsPublish(content []byte, html bool) (string, error) {
	if html {
		return b.store.TrackEvent(newsHTMLPrefix, content)
	}
	return b.store.TrackEvent(newsTextPrefix, content)
}

// Publish news with TTL.
// Rationale: usually the keeping of all news forever no needed, it is wasted space resource,
// good value for TTL is 30 days.
func (b *Bot) NewsPublishWithTTL(content []byte, html bool, ttl time.Duration) (id string, err error) {
	if html {
		return b.store.TrackEventWithTTL(newsHTMLPrefix, content, ttl)
	}
	return b.store.TrackEventWithTTL(newsTextPrefix, content, ttl)
}

// FetchNews fetches personal news stream.
func (b *Bot) FetchNews(peerID string) {
	log.Printf("⧼fetch news⧽ peer: %s", peerID)
	var offset string
	if lastRead, err := b.store.LoadData(readPrefix + peerID); err == nil {
		offset = string(lastRead)
	}
	log.Printf("⧼fetch news⧽ last read: %s", offset)

	b.store.IterEvents(newsHTMLPrefix, offset, func(id []byte, data []byte) bool {
		safeText := htmlpart.ForceOneLine.ReplaceAll(data, []byte(""))
		msg := protocol.NewTextMessage(b.id, protocol.GhostMessage_HTML, string(safeText)) // todo: considering use bytes for messages
		if err := b.trackPush(msg.Id, string(id), peerID); err != nil {
			log.Printf("⧼fetch news⧽ track push failed: %v", err)
			return false
		}
		b.im.Send(msg, peerID)
		return true
	})

	b.store.IterEvents(newsTextPrefix, offset, func(id []byte, data []byte) bool {
		safeText := strings.ReplaceAll(string(data), "\n", "<br>")
		msg := protocol.NewTextMessage(b.id, protocol.GhostMessage_TEXT, safeText)
		if err := b.trackPush(msg.Id, string(id), peerID); err != nil {
			log.Printf("⧼fetch news⧽ track push failed: %v", err)
			return false
		}
		b.im.Send(msg, peerID)
		return true
	})
}

func (b *Bot) StartSubscribersConnector() {
	logInit("start subscribers connector")

	go func() {
		// note: do not use context timeout!
		ctx := context.Background()
		for {
			// notify only subscribers
			peers, err := b.rt.FindPeers(ctx, b.topic)
			if err != nil {
				log.Printf("⧼subscribers⧽ find peers error: %s, sleep 10 seconds...", err)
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
					log.Printf("⧼subscribers⧽ ✕ Connect to peer %s %q", p.ID, p.Addrs)
				} else {
					log.Printf("⧼subscribers⧽ ✓ Connect to peer %s %q", p.ID, p.Addrs)
				}
			}
			time.Sleep(time.Minute)
		}
	}()
}

func (b *Bot) StartNews() {
	logInit("start news")
	go func() {
		for {
			// notify only subscribers
			for contact := range b.roster.All() {
				log.Printf("⧼start news⧽ loop over roster: %s", contact.ID)
				// note: use peer.Decode instead of simple wrapping peer.ID(id)!
				p, err := peer.Decode(contact.ID)
				if err != nil {
					log.Println(err)
				}
				if b.h.Network().Connectedness(p) == network.Connected {
					log.Printf("⧼start news⧽ peer %s connected, push news", contact.ID)
					go b.FetchNews(contact.ID)
				}
			}
			time.Sleep(time.Minute)
		}
	}()
}

func (b *Bot) KeepAnnouncing() {
	go func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		logInit(fmt.Sprintf("Bot %q entered to rooms: %q", b.name,
			[]string{node.GlobalRoom, b.topic}))

		for {
			util.Advertise(ctx, b.rt, node.GlobalRoom)
			util.Advertise(ctx, b.rt, b.topic)
			time.Sleep(time.Minute)
		}
	}()
}

func (b *Bot) WithNews() *Bot {
	b.newsEnabled = true
	return b
}

func (b *Bot) WithConnectSubscribers() *Bot {
	b.connectSubscribers = true
	return b
}
