package chat

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"html/template"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// logger is the package logger: delivery failures go to the console and to the
// UI log tab.
var logger = logging.New("chat")

const (
	// botStopCommand is the bot command that ends a subscription.
	botStopCommand = "/stop"
	// botStopTimeout bounds the best-effort stop control: the sweeper retries
	// it on the next run, so a slow peer must not hold the sender.
	botStopTimeout = 5 * time.Second
)

type Channel interface {
	// Send sends an already marshaled message payload to the given peer and
	// returns an error if delivery failed.
	Send(ctx context.Context, payload []byte, to types.PeerID) error
}

type Repository interface {
	PeerID(id types.GhostID) types.PeerID
	Alias(id types.GhostID) string
}

// Notifier is the UI notification contract this service actually uses.
type Notifier interface {
	NotifySend(msgID string, text any, to types.GhostID, alias string)
	NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string)
	NotifySendForward(msgID, note string, inner *protocol.GhostMessage, to types.GhostID, alias string)
	NotifyReaction(messageID, from, code string)
	NotifyReactionDelete(messageID, from string)
	NotifyFailed(msgID string)
	NotifyAlert(text string)
}

// messageStore stores outgoing messages, their delivery status and reaction
// state.
type messageStore interface {
	SaveMessage(peer types.GhostID, id, data []byte, status messages.Status, direction messages.Direction) ([]byte, error)
	UpdateMessageStatus(id []byte, update func(current messages.Status) messages.Status) error
	RawMessage(id []byte) ([]byte, error)
	Reaction(msgID string, from types.GhostID) (string, bool, error)
	SaveReaction(msgID string, from types.GhostID, code string) error
	DeleteReaction(msgID string, from types.GhostID) error
}

type Service struct {
	channel Channel
	timeout time.Duration
	repo    Repository
	notify  Notifier
	store   messageStore

	from   string
	fromID types.GhostID
}

// marshal marshals msg once so the same bytes go to storage and the wire.
func (s Service) marshal(msg *protocol.GhostMessage, to types.GhostID) ([]byte, error) {
	data, err := proto.Marshal(msg)
	if err != nil {
		logger.Fail("failed to marshal message", "to", s.repo.Alias(to), "error", err)
		s.notify.NotifyAlert(err.Error())
		return nil, fmt.Errorf("failed to marshal message: %w", err)
	}
	return data, nil
}

// save stores an outgoing message. A storage failure is logged and does not
// block delivery: the message is still sent and shown.
func (s Service) save(msg *protocol.GhostMessage, data []byte, to types.GhostID) {
	if s.store == nil {
		return
	}
	if _, err := s.store.SaveMessage(to, []byte(msg.GetId()), data, messages.Pending, messages.Outgoing); err != nil {
		logger.Warn("failed to save outgoing message", "to", s.repo.Alias(to), "error", err)
	}
}

// setStatus updates the delivery status of a recorded outgoing message. A
// storage failure is logged and does not change the send result.
func (s Service) setStatus(msgID string, status messages.Status) {
	if s.store == nil {
		return
	}
	err := s.store.UpdateMessageStatus([]byte(msgID), func(current messages.Status) messages.Status {
		if current == messages.Delivered || current == messages.Received {
			return current
		}
		return status
	})
	if err != nil {
		logger.Warn("failed to update outgoing message status", "id", msgID, "error", err)
	}
}

// sendData sends an already marshaled payload to a saved contact.
func (s Service) sendData(data []byte, to types.GhostID) error {
	return s.sendDataTo(data, s.repo.PeerID(to))
}

// sendDataTo sends an already marshaled payload to a raw peer ID. A meet
// request is sent to a peer outside contacts, so it cannot be
// resolved through the contact repository.
func (s Service) sendDataTo(data []byte, to types.PeerID) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	if err = s.channel.Send(ctx, data, to); err != nil {
		logger.Fail("failed to send message", "to", to, "error", err)
		if alert := errors.Unwrap(err); alert != nil {
			s.notify.NotifyAlert(alert.Error())
		} else {
			s.notify.NotifyAlert(err.Error())
		}
	}
	return
}

// sendWithStatus sends the marshaled message and records the transport result:
// Sent on success, Failed on error. A failure is also published to the UI so
// the message line can be painted with the alert rail. The original error is
// returned.
func (s Service) sendWithStatus(msg *protocol.GhostMessage, data []byte, to types.GhostID) error {
	err := s.sendData(data, to)
	if err != nil {
		s.setStatus(msg.GetId(), messages.Failed)
		s.notify.NotifyFailed(msg.GetId())
	} else {
		s.setStatus(msg.GetId(), messages.Sent)
	}
	return err
}

func (s Service) SendText(text string, to types.GhostID) (string, error) {
	safeText := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_TEXT, text)
	data, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	s.save(msg, data, to)
	s.notify.NotifySend(msg.GetId(), template.HTML(safeText), to, s.repo.Alias(to)) //nolint:gosec // safeText is escaped with html.EscapeString
	return msg.GetId(), s.sendWithStatus(msg, data, to)
}

// SetReaction attaches a reaction code to the message at to. The reaction is
// stored as state attached to the message, not as a history message, so it is
// loaded with the message on a cold start and never renders a row of its own.
// Only the peer's messages are a valid target: a user cannot react to the
// messages they sent.
func (s Service) SetReaction(msgID, code string, to types.GhostID) (string, error) {
	if err := s.checkReactionTarget(msgID); err != nil {
		return "", err
	}
	return s.sendReaction(msgID, code, to)
}

// ToggleReaction sets code on the message at to, or removes the user's current
// reaction when code is already set. A chip click uses it as a toggle.
func (s Service) ToggleReaction(msgID, code string, to types.GhostID) (string, error) {
	if err := s.checkReactionTarget(msgID); err != nil {
		return "", err
	}

	current, ok, err := s.store.Reaction(msgID, s.fromID)
	if err != nil {
		return "", fmt.Errorf("failed to read reaction: %w", err)
	}
	if ok && current == code {
		return s.removeReaction(msgID, to)
	}
	return s.sendReaction(msgID, code, to)
}

// checkReactionTarget verifies that msgID exists and was not sent by the local
// user.
func (s Service) checkReactionTarget(msgID string) error {
	if s.store == nil {
		return errors.New("message store is nil")
	}
	body, err := s.store.RawMessage([]byte(msgID))
	if err != nil {
		return fmt.Errorf("failed to load message: %w", err)
	}
	target := new(protocol.GhostMessage)
	if err := proto.Unmarshal(body, target); err != nil {
		return fmt.Errorf("failed to decode message: %w", err)
	}
	if target.SenderID() == s.fromID {
		return errors.New("failed to react to own message")
	}
	return nil
}

// sendReaction stores and sends a reaction with a non-empty code.
func (s Service) sendReaction(msgID, code string, to types.GhostID) (string, error) {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_REACTION, msgID)
	msg.Blob = []byte(code)
	data, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	if err := s.store.SaveReaction(msgID, s.fromID, code); err != nil {
		logger.Warn("failed to save reaction", "msgID", msgID, "from", s.fromID, "error", err)
	}
	s.notify.NotifyReaction(msgID, string(s.fromID), code)
	return msg.GetId(), s.sendData(data, to)
}

// removeReaction deletes the user's reaction locally and sends REACTION_DELETE
// to the peer.
func (s Service) removeReaction(msgID string, to types.GhostID) (string, error) {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_REACTION_DELETE, msgID)
	data, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	if err := s.store.DeleteReaction(msgID, s.fromID); err != nil {
		logger.Warn("failed to delete reaction", "msgID", msgID, "from", s.fromID, "error", err)
	}
	s.notify.NotifyReactionDelete(msgID, string(s.fromID))
	return msg.GetId(), s.sendData(data, to)
}

func (s Service) SendRawHTML(html string, to types.GhostID) (string, error) {
	// todo: outgoing HTML is sent unsanitized (recipients sanitize it, but the
	// local UI shows the raw html too); sanitize or clearly document the trust
	// boundary for bot HTML.
	safeText := strings.ReplaceAll(html, "\n", "")
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_HTML, safeText)
	data, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	s.save(msg, data, to)
	s.notify.NotifySend(msg.GetId(), safeText, to, s.repo.Alias(to))
	return msg.GetId(), s.sendWithStatus(msg, data, to)
}

// sendMeetTo sends a MEET control message to a raw peer ID. Meet messages are
// not stored and need no ACK, otherwise every contact would answer.
func (s Service) sendMeetTo(t protocol.GhostMessage_Type, alias string, to types.PeerID) error {
	msg := protocol.NewTextMessage(s.fromID, t, alias)
	data, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal meet message: %w", err)
	}
	return s.sendDataTo(data, to)
}

// sendMeet sends a MEET control message to a saved contact.
func (s Service) sendMeet(t protocol.GhostMessage_Type, alias string, to types.GhostID) {
	_ = s.sendMeetTo(t, alias, s.repo.PeerID(to))
}

// SendMeetRequest asks the peer to meet, carrying the local alias.
func (s Service) SendMeetRequest(alias string, to types.PeerID) error {
	return s.sendMeetTo(protocol.GhostMessage_MEET_REQUEST, alias, to)
}

// SendMeetAccept accepts a meet request, carrying the local alias.
func (s Service) SendMeetAccept(alias string, to types.PeerID) error {
	return s.sendMeetTo(protocol.GhostMessage_MEET_ACCEPT, alias, to)
}

// SendMeetDecline declines a meet request, carrying the local alias.
func (s Service) SendMeetDecline(alias string, to types.PeerID) error {
	return s.sendMeetTo(protocol.GhostMessage_MEET_DECLINE, alias, to)
}

// SendMeetAck confirms delivery of a MEET_REQUEST; it does not accept it.
func (s Service) SendMeetAck(to types.PeerID) error {
	return s.sendMeetTo(protocol.GhostMessage_MEET_ACK, "", to)
}

// SendMeetUpdate announces the local alias to a saved contact.
func (s Service) SendMeetUpdate(alias string, to types.GhostID) {
	s.sendMeet(protocol.GhostMessage_MEET_UPDATE, alias, to)
}

func (s Service) SendBotManifest(manifest string, to types.GhostID) {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_SPEC, manifest)
	_ = s.Send(msg, to)
}

func (s Service) SendImage(data []byte, title string, to types.GhostID) {
	msg := protocol.NewBlobMessage(s.fromID, protocol.GhostMessage_IMAGE, data, title)
	payload, err := s.marshal(msg, to)
	if err != nil {
		return
	}
	s.save(msg, payload, to)
	bs64 := base64.StdEncoding.EncodeToString(data)
	s.notify.NotifySendImage(msg.GetId(), bs64, title, to, s.repo.Alias(to))
	_ = s.sendWithStatus(msg, payload, to)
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

// SendBotStop asks a bot to stop the subscription. It is a control message: it
// is neither stored nor shown, and a delivery failure is only logged because
// the sweeper retries it on the next run. The peer is passed in because
// the contact may already be gone from the roster.
func (s Service) SendBotStop(peer types.PeerID, to types.GhostID) {
	if peer == "" {
		return
	}

	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_TEXT, botStopCommand)
	data, err := proto.Marshal(msg)
	if err != nil {
		logger.Warn("failed to marshal the bot stop message", "to", to, "error", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), botStopTimeout)
	defer cancel()

	if err := s.channel.Send(ctx, data, peer); err != nil {
		logger.Warn("failed to send the bot stop message", "to", to, "error", err)
	}
}

// SendAck acknowledges a message from a saved contact.
func (s Service) SendAck(msgID string, to types.GhostID) error {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_ACK, msgID)
	return s.Send(msg, to)
}

func (s Service) Send(msg *protocol.GhostMessage, to types.GhostID) error {
	data, err := s.marshal(msg, to)
	if err != nil {
		return err
	}
	return s.sendData(data, to)
}

func NewService(id types.GhostID, alias string, channel Channel, repo Repository, timeout time.Duration, notifier Notifier, store messageStore) Service {
	return Service{from: alias, fromID: id, channel: channel, repo: repo, timeout: timeout, notify: notifier, store: store}
}
