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

func (s *Service) Log(tag, format string, data ...any) {
	log.Printf(fmt.Sprintf("⧼%s⧽ %s", tag, format), data...)
}

func (s *Service) Prefix(html bool) string {
	if html {
		return htmlPrefix
	}
	return textPrefix
}

// Publish news.
// The process of publishing is intended simple: save the news to database and forget,
// other separate goroutines may fetch the news from database (see FetchNews)
// and send them to users.
func (s *Service) Publish(topic string, content []byte, html bool) (string, error) {
	return s.events.TrackEvent(s.Prefix(html), topic+":", content)
}

// Publish news with TTL.
// Rationale: usually the keeping of all news forever no needed, it is wasted space resource,
// good value for TTL is 30 days.
func (s *Service) PublishWithTTL(topic string, content []byte, html bool, ttl time.Duration) (id string, err error) {
	return s.events.TrackEventWithTTL(s.Prefix(html), topic+":", content, ttl)
}

// Fetch personal news stream.
func (s *Service) Fetch(user types.GhostID) {
	tag := "fetch news"
	s.Log(tag, "peer: %s", user)

	cursorPos, err := s.pusher.LastRead(user)
	if err != nil {
		s.Log("ERR", "%v", err)
	}
	s.Log(tag, "cursorPos: %s", cursorPos)

	topics, err := s.subs.Subscriptions(user)
	if err != nil {
		s.Log("ERR", "get user subcsriptions failed: %v", err)
	}

	htmPrefix := []byte(htmlPrefix)
	txtPrefix := []byte(textPrefix)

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
		s.events.IterEvents(htmPrefix, tag, cursorPos, func(eventID []byte, data []byte) bool {
			log.Printf("iter events %s", eventID)
			safeText := htmlpart.ForceOneLine(data)
			msgID, err := s.sender.SendRawHTML(string(safeText), user)
			if err != nil {
				s.Log("ERR", "%v", err)
				return false
			}
			if err := s.pusher.TrackPush(msgID, string(eventID), user); err != nil {
				s.Log("ERR", "%v", err)
			}
			return stophtm()
		})

		stoptxt := stopper(5) // do not spam users: end maximum 5 text messages in minute
		s.events.IterEvents(txtPrefix, tag, cursorPos, func(eventID []byte, data []byte) bool {
			safeText := strings.ReplaceAll(string(data), "\n", "<br>")
			msgID, err := s.sender.SendText(safeText, user)
			if err != nil {
				s.Log("ERR", "%v", err)
				return false
			}
			if err := s.pusher.TrackPush(msgID, string(eventID), user); err != nil {
				s.Log("ERR", "%v", err)
			}
			return stoptxt()
		})
	}
}
