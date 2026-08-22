package news

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/storage/events"
	"github.com/1buran/ghost-messenger/ghost/types"
)

const (
	htmlPrefix = "news:html:" // user news in html format
	textPrefix = "news:text:" // user news in text format
)

type EventsRepository interface {
	IterEvents(prefix, tag, afterID []byte, fn events.IterFunc) error
	TrackEvent(prefix, tag string, data []byte) (id string, err error)
	TrackEventWithTTL(prefix, tag string, data []byte, ttl time.Duration) (id string, err error)
}

type SubscriptionsRepository interface {
	Subscriptions(user types.GhostID) (subscriptions [][]byte, err error)
}

type Sender interface {
	SendRawHTML(html string, to types.GhostID) (string, error)
	SendText(text string, to types.GhostID) (string, error)
}

type Pusher interface {
	TrackPush(msgID, eventID string, user types.GhostID) error
	LastRead(user types.GhostID) ([]byte, error)
}

type Service struct {
	events EventsRepository
	subs   SubscriptionsRepository
	sender Sender
	pusher Pusher
}

func NewService(
	events EventsRepository,
	subs SubscriptionsRepository,
	sender Sender,
	pusher Pusher,
) *Service {
	return &Service{
		events: events,
		subs:   subs,
		sender: sender,
		pusher: pusher,
	}
}

func (s *Service) Logf(tag, format string, data ...any) {
	log.Printf(fmt.Sprintf("⧼%s⧽ %s", tag, format), data...)
}

func (s *Service) Prefix(html bool) string {
	if html {
		return htmlPrefix
	}
	return textPrefix
}

// Publish saves news to the database and returns its event ID.
// Other goroutines may fetch the news later (see Fetch) and send it to users.
func (s *Service) Publish(topic string, content []byte, html bool) (string, error) {
	return s.events.TrackEvent(s.Prefix(html), topic+":", content)
}

// PublishWithTTL saves news with a time-to-live and returns its event ID.
// A good default TTL is 30 days; keeping all news forever wastes storage space.
func (s *Service) PublishWithTTL(topic string, content []byte, html bool, ttl time.Duration) (id string, err error) {
	return s.events.TrackEventWithTTL(s.Prefix(html), topic+":", content, ttl)
}

// Fetch delivers the user's unread news to them.
func (s *Service) Fetch(user types.GhostID) {
	tag := "fetch news"
	s.Logf(tag, "peer: %s", user)

	cursorPos, err := s.pusher.LastRead(user)
	if err != nil {
		s.Logf("ERR", "%v", err)
	}
	s.Logf(tag, "cursorPos: %s", cursorPos)

	topics, err := s.subs.Subscriptions(user)
	if err != nil {
		s.Logf("ERR", "get user subcsriptions failed: %v", err)
	}

	htmPrefix := []byte(htmlPrefix)
	txtPrefix := []byte(textPrefix)

	stopper := func(limit int) func() bool {
		var n int
		return func() bool {
			n++
			return n <= limit
		}
	}

	for _, topic := range topics {
		topic = append(topic, []byte(":")...)
		stophtm := stopper(5) // do not spam users: end maximum 5 html messages in minute
		_ = s.events.IterEvents(htmPrefix, topic, cursorPos, func(eventID []byte, data []byte) bool {
			log.Printf("iter events %s", eventID)
			safeText := htmlpart.ForceOneLine(data)
			msgID, err := s.sender.SendRawHTML(string(safeText), user)
			if err != nil {
				s.Logf("ERR", "%v", err)
				return false
			}
			if err := s.pusher.TrackPush(msgID, string(eventID), user); err != nil {
				s.Logf("ERR", "%v", err)
			}
			return stophtm()
		})

		stoptxt := stopper(5) // do not spam users: end maximum 5 text messages in minute
		_ = s.events.IterEvents(txtPrefix, topic, cursorPos, func(eventID []byte, data []byte) bool {
			safeText := strings.ReplaceAll(string(data), "\n", "<br>")
			msgID, err := s.sender.SendText(safeText, user)
			if err != nil {
				s.Logf("ERR", "%v", err)
				return false
			}
			if err := s.pusher.TrackPush(msgID, string(eventID), user); err != nil {
				s.Logf("ERR", "%v", err)
			}
			return stoptxt()
		})
	}
}
