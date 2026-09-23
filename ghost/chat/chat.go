package chat

import (
	"context"
	"encoding/base64"
	"errors"
	"html"
	"html/template"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/ghost/logging"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/types"
)

// logger is the package logger: delivery failures go to the console and to the
// UI log tab.
var logger = logging.New("chat")

type Channel interface {
	// Send sends msg to the given peer and returns an error if delivery failed.
	Send(ctx context.Context, msg *protocol.GhostMessage, to types.PeerID) error
}

type Repository interface {
	PeerID(id types.GhostID) types.PeerID
	Alias(id types.GhostID) string
}

// Notifier is the UI notification contract this service actually uses.
type Notifier interface {
	NotifySend(msgID string, text any, to types.GhostID, alias string)
	NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string)
	NotifyAlert(text string)
}

type Service struct {
	channel Channel
	timeout time.Duration
	repo    Repository
	notify  Notifier

	from   string
	fromID types.GhostID
}

func (s Service) SendText(text string, to types.GhostID) (string, error) {
	safeText := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_TEXT, text)
	s.notify.NotifySend(msg.GetId(), template.HTML(safeText), to, s.repo.Alias(to)) //nolint:gosec // safeText is escaped with html.EscapeString
	return msg.GetId(), s.Send(msg, to)
}

func (s Service) SendRawHTML(html string, to types.GhostID) (string, error) {
	// todo: outgoing HTML is sent unsanitized (recipients sanitize it, but the
	// local UI shows the raw html too); sanitize or clearly document the trust
	// boundary for bot HTML.
	safeText := strings.ReplaceAll(html, "\n", "")
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_HTML, safeText)
	s.notify.NotifySend(msg.GetId(), safeText, to, s.repo.Alias(to))
	return msg.GetId(), s.Send(msg, to)
}

func (s Service) SendMeet(alias string, to types.GhostID) {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_MEET, alias)
	_ = s.Send(msg, to) // no need ack cos it will be like DDOS from all contacts
}

func (s Service) SendBotManifest(manifest string, to types.GhostID) {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_SPEC, manifest)
	_ = s.Send(msg, to)
}

func (s Service) SendImage(data []byte, title string, to types.GhostID) {
	msg := protocol.NewBlobMessage(s.fromID, protocol.GhostMessage_IMAGE, data, title)
	bs64 := base64.StdEncoding.EncodeToString(data)
	s.notify.NotifySendImage(msg.GetId(), bs64, title, to, s.repo.Alias(to))
	_ = s.Send(msg, to)
}

func (s Service) SendSubscribe(room string, to types.GhostID) (string, error) {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_SUBSCRIBE, room)
	return msg.GetId(), s.Send(msg, to)
}

func (s Service) SendUnsubscribe(room string, to types.GhostID) string {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_UNSUBSCRIBE, room)
	_ = s.Send(msg, to)
	return msg.GetId()
}

func (s Service) SendAck(msgID string, to types.GhostID) error {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_ACK, msgID)
	return s.Send(msg, to)
}

func (s Service) Send(msg *protocol.GhostMessage, to types.GhostID) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	peer := s.repo.PeerID(to)
	if err = s.channel.Send(ctx, msg, peer); err != nil {
		logger.Fail("failed to send message", "to", s.repo.Alias(to), "error", err)
		if alert := errors.Unwrap(err); alert != nil {
			s.notify.NotifyAlert(alert.Error())
		} else {
			s.notify.NotifyAlert(err.Error())
		}
	}
	return
}

func NewService(id types.GhostID, alias string, channel Channel, repo Repository, timeout time.Duration, notifier Notifier) Service {
	return Service{from: alias, fromID: id, channel: channel, repo: repo, timeout: timeout, notify: notifier}
}
