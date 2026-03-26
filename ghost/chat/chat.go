package chat

import (
	"context"
	"errors"
	"html"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
)

type Channel interface {
	// Send method should send message to channel and return error or send back Ack
	Send(ctx context.Context, msg *protocol.GhostMessage, to string) error
}

type Service struct {
	channel Channel
	timeout time.Duration

	from, fromID string // peer alias and id
}

func (s Service) SendText(text, to string) {
	safeText := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	msg := protocol.NewMessage(s.fromID, protocol.GhostMessage_CHAT, text)
	sse.NotifyAboutSend(msg.Id, s.from, safeText)
	if ok := s.send(msg, to); ok {
		sse.NotifyAboutAck(msg.Id)
	}
}

func (s Service) SendMeet(to, alias string) {
	msg := protocol.NewMessage(s.fromID, protocol.GhostMessage_MEET, alias)
	s.send(msg, to)
}

func (s Service) send(msg *protocol.GhostMessage, to string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	if err := s.channel.Send(ctx, msg, to); err != nil {
		sse.NotifyAboutError(err.Error())
		if alert := errors.Unwrap(err); alert != nil {
			sse.NotifyAboutAlert(alert.Error())
		} else {
			sse.NotifyAboutAlert(err.Error())
		}
		return false
	}
	return true
}

func NewService(id, alias string, channel Channel, timeout time.Duration) Service {
	return Service{from: alias, fromID: id, channel: channel, timeout: timeout}
}
