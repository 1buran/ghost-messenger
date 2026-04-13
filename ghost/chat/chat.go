package chat

import (
	"context"
	"encoding/base64"
	"errors"
	"html"
	"html/template"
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

func (s Service) SendText(text, to, peer, name string) {
	safeText := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_TEXT, text)
	sse.NotifyAboutSend(msg.Id, name, template.HTML(safeText), peer)
	s.Send(msg, to)
}

func (s Service) SendRawHTML(html, to, peer, name string) {
	safeText := strings.ReplaceAll(html, "\n", "")
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_HTML, safeText)
	sse.NotifyAboutSend(msg.Id, name, safeText, peer)
	s.Send(msg, to)
}

func (s Service) SendMeet(to, alias string) {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_MEET, alias)
	s.Send(msg, to) // no need ack cos it will be like DDOS from all contacts
}

func (s Service) SendImage(data []byte, to, peer, name, title string) {
	msg := protocol.NewBlobMessage(s.fromID, protocol.GhostMessage_IMAGE, data, title)
	bs64 := base64.StdEncoding.EncodeToString(data)
	sse.NotifyAboutSendImage(msg.Id, name, bs64, title, peer)
	s.Send(msg, to)
}

func (s Service) SendSubscribe(to, room string) string {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_SUBSCRIBE, room)
	s.Send(msg, to)
	return msg.Id
}

func (s Service) SendUnsubscribe(to, room string) string {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_UNSUBSCRIBE, room)
	s.Send(msg, to)
	return msg.Id
}

func (s Service) SendAck(to, msgID string) {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_ACK, msgID)
	s.Send(msg, to)
}

func (s Service) Send(msg *protocol.GhostMessage, to string) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	if err = s.channel.Send(ctx, msg, to); err != nil {
		sse.NotifyAboutError(err.Error())
		if alert := errors.Unwrap(err); alert != nil {
			sse.NotifyAboutAlert(alert.Error())
		} else {
			sse.NotifyAboutAlert(err.Error())
		}
	}
	return
}

func NewService(id, alias string, channel Channel, timeout time.Duration) Service {
	return Service{from: alias, fromID: id, channel: channel, timeout: timeout}
}
