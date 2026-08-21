package bot

import (
	"fmt"
	"log"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/storage/events"
)

// Print help.
func (b *Bot) Help(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)

	_ = Templates.ExecuteTemplate(&buf, "help.txt",
		map[string]any{"Name": b.name, "Commands": b.handlersTemplateContext()})

	_, _ = b.im.SendText(buf.String(), msg.SenderID())
}

// Meet with user: save it in bot roster and send to her/him bot manifest.
func (b *Bot) Meet(msg *protocol.GhostMessage) {
	b.im.SendMeet(b.name, msg.SenderID())
	b.SendManifest(msg.SenderID())
}

// Print user subscriptions.
func (b *Bot) Subscriptions(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)

	subscriptions, err := b.subs.Subscriptions(msg.SenderID())
	if err != nil {
		log.Println(err)
		return
	}

	buf.WriteString("My subscriptions:\n")
	for _, s := range subscriptions {
		fmt.Fprintf(&buf, "- %s\n", s)
	}

	_, _ = b.im.SendText(buf.String(), msg.SenderID())
}

// Stop bot: remove user from bot roster.
// The bot will forget about user and never send to here/him any newsletter.
func (b *Bot) Stop(msg *protocol.GhostMessage) {
	user := msg.SenderID()

	b.roster.Delete(user)
	if err := b.subs.DeleteAllSubscriptions(user); err != nil {
		log.Println(err)
	}

	unsID := b.im.SendUnsubscribe(b.room, user)
	if err := b.subs.RegisterUnsubscribeNotify(unsID, user); err != nil {
		log.Println(err)
	}
}

// Subscribe on topic.
func (b *Bot) Subscribe(msg *protocol.GhostMessage) {
	user := msg.SenderID()
	if !b.roster.Saved(user) { // unknown sender, do nothing
		return
	}

	// prevent load spam the new subscribers, do not sent them all news from db:
	_ = b.pusher.UpdateLastRead(user, events.GenerateID())

	subID, err := b.im.SendSubscribe(b.room, user)
	if err != nil {
		log.Println(err)
	}
	_ = b.subs.RegisterSubscribeNotify(subID, user)

	topics, ok := strings.CutPrefix(msg.GetText(), "/subscribe")
	if !ok {
		return
	}

	for topic := range strings.SplitSeq(topics, " ") {
		topic = strings.TrimSpace(topic)

		if topic == "" {
			continue // todo: think about wildcard case "*"
		}

		if err := b.subs.Subscribe(msg.SenderID(), topic); err == nil {
			_, _ = b.SendMessage(fmt.Sprintf("You have been subscribed to topic %q!", topic),
				msg.SenderID())
		} else {
			Log("Subscriptions", "subscribe on topic %q failed: %v", topic, err)
		}
	}
}

// Unsubscribe from topic.
func (b *Bot) Unsubscribe(msg *protocol.GhostMessage) {
	user := msg.SenderID()
	if !b.roster.Saved(user) {
		return
	}

	topics, ok := strings.CutPrefix(msg.GetText(), "/unsubscribe")
	if !ok {
		return
	}

	for topic := range strings.SplitSeq(topics, " ") {
		topic = strings.TrimSpace(topic)

		if topic == "" {
			continue // todo: think about wildcard case "*"
		}

		if err := b.subs.Unsubscribe(user, topic); err == nil {
			_, _ = b.SendMessage(fmt.Sprintf("You have been unsubscribed from topic %q!", topic),
				msg.SenderID())
		} else {
			Log("Subscriptions", "unsubscribe from topic %q failed: %v", topic, err)
		}
	}
}
