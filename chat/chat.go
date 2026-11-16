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
	Saved(id types.GhostID) bool
}

// Notifier is the UI notification contract this service actually uses.
type Notifier interface {
	NotifySend(msgID string, text any, to types.GhostID, alias string)
	NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string)
	NotifySendForward(msgID, note string, inner *protocol.GhostMessage, to types.GhostID, alias string)
	NotifyReaction(messageID, from, code string)
	NotifyReactionDelete(messageID, from string)
	NotifyDeleted(msgID string, peer types.GhostID, alias string, ts time.Time, outgoing bool)
	// NotifyEdited replaces the rendered message row with the edited payload.
	NotifyEdited(msg messages.Message, alias string)
	NotifyFailed(msgID string)
	NotifyAlert(text string)
}

// messageStore stores outgoing messages, their delivery status and reaction
// state.
type messageStore interface {
	SaveMessage(peer types.GhostID, id, data []byte, status messages.Status, direction messages.Direction) ([]byte, error)
	StartMessageSend(id []byte) (messages.QueuedMessage, bool, error)
	AwaitMessageAck(id []byte) error
	RequeueMessage(id []byte) error
	FailMessage(id []byte) error
	RawMessage(id []byte) ([]byte, error)
	Message(id []byte) (messages.Message, error)
	MarkMessageDeleted(id, data []byte) error
	MarkMessageEdited(id, data []byte) error
	Reaction(msgID string, from types.GhostID) (string, bool, error)
	SaveReaction(msgID string, from types.GhostID, code string) error
	DeleteReaction(msgID string, from types.GhostID) error
}

// permanentError marks a transport error that cannot be fixed by retrying.
type permanentError interface {
	Permanent() bool
}

func isPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p) && p.Permanent()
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

// save stores an outgoing message in the durable queue.
func (s Service) save(msg *protocol.GhostMessage, data []byte, to types.GhostID) error {
	if s.store == nil {
		return errors.New("message store is nil")
	}
	if err := s.checkContact(to); err != nil {
		return err
	}
	if _, err := s.store.SaveMessage(to, []byte(msg.GetId()), data, messages.Queued, messages.Outgoing); err != nil {
		logger.Warn("failed to save outgoing message", "to", s.repo.Alias(to), "error", err)
		return fmt.Errorf("failed to save outgoing message: %w", err)
	}
	return nil
}

// checkContact verifies that to is a saved contact; conversation data must not
// be stored for an arbitrary Ghost ID.
func (s Service) checkContact(to types.GhostID) error {
	if to == "" || !s.repo.Saved(to) {
		return errors.New("contact is not saved")
	}
	return nil
}

// deliver writes an already marshaled payload to the peer.
func (s Service) deliver(data []byte, to types.PeerID) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	return s.channel.Send(ctx, data, to)
}

// sendData sends an already marshaled payload to a saved contact.
func (s Service) sendData(data []byte, to types.GhostID) error {
	return s.sendDataTo(data, s.repo.PeerID(to))
}

// sendDataTo is the control-message path: a meet request is sent to a peer
// outside contacts, so it cannot be resolved through the contact repository.
func (s Service) sendDataTo(data []byte, to types.PeerID) (err error) {
	if err = s.deliver(data, to); err != nil {
		logger.Fail("failed to send message", "to", to, "error", err)
		if alert := errors.Unwrap(err); alert != nil {
			s.notify.NotifyAlert(alert.Error())
		} else {
			s.notify.NotifyAlert(err.Error())
		}
	}
	return
}

// Deliver sends one stored message by ID. The queue worker calls it; a direct
// caller may also use it after SaveText when it wants an immediate attempt. A
// retryable failure is returned so the worker stops draining the peer.
func (s Service) Deliver(id []byte) error {
	if s.store == nil {
		return errors.New("message store is nil")
	}

	item, started, err := s.store.StartMessageSend(id)
	if err != nil {
		logger.Warn("failed to start message send", "id", string(id), "error", err)
		return err
	}
	if !started {
		return nil
	}

	data, err := s.store.RawMessage(id)
	if errors.Is(err, messages.ErrDeleted) {
		// The message was deleted after the worker claimed it; its payload is
		// already wiped and must not reach the peer.
		return nil
	}
	if err != nil {
		logger.Fail("failed to load queued message", "id", string(item.ID), "peer", item.Peer, "error", err)
		if ferr := s.store.FailMessage(id); ferr != nil {
			logger.Fail("failed to fail queued message", "id", string(item.ID), "error", ferr)
		}
		s.notify.NotifyFailed(string(item.ID))
		return nil
	}

	if err := s.deliver(data, s.repo.PeerID(item.Peer)); err != nil {
		return s.handleSendError(item, err)
	}

	if err := s.store.AwaitMessageAck(id); err != nil {
		logger.Warn("failed to mark message waiting for ack", "id", string(item.ID), "error", err)
	}
	return nil
}

// handleSendError requeues a retryable failure and fails a permanent one. A
// retryable failure is only logged: the message is postponed, not failed. The
// full transport error is debug-only because libp2p prints every dial attempt.
func (s Service) handleSendError(item messages.QueuedMessage, err error) error {
	if isPermanent(err) {
		logger.Fail("failed to send message permanently", "peer", item.Peer, "id", string(item.ID), "error", err)
		if ferr := s.store.FailMessage(item.ID); ferr != nil {
			logger.Fail("failed to fail queued message", "id", string(item.ID), "error", ferr)
		}
		s.notify.NotifyFailed(string(item.ID))
		s.notify.NotifyAlert(err.Error())
		return nil
	}

	logger.Warn("message postponed", "peer", item.Peer, "id", string(item.ID))
	logger.Debug("message postponed", "peer", item.Peer, "id", string(item.ID), "error", err)
	if rerr := s.store.RequeueMessage(item.ID); rerr != nil {
		logger.Fail("failed to requeue message", "id", string(item.ID), "error", rerr)
	}
	return err
}

// SaveText stores a text message in the outgoing queue and publishes it to the
// UI. Delivery is performed later by the queue worker.
func (s Service) SaveText(text string, to types.GhostID) (string, error) {
	safeText := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_TEXT, text)
	data, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	if err := s.save(msg, data, to); err != nil {
		return msg.GetId(), err
	}
	s.notify.NotifySend(msg.GetId(), template.HTML(safeText), to, s.repo.Alias(to)) //nolint:gosec // safeText is escaped with html.EscapeString
	return msg.GetId(), nil
}

// SendText stores a text message and attempts delivery immediately. The outbox
// uses SaveText and lets the worker deliver the message.
func (s Service) SendText(text string, to types.GhostID) (string, error) {
	if s.store == nil {
		safeText := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
		msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_TEXT, text)
		data, err := s.marshal(msg, to)
		if err != nil {
			return msg.GetId(), err
		}
		if err := s.checkContact(to); err != nil {
			return msg.GetId(), err
		}
		s.notify.NotifySend(msg.GetId(), template.HTML(safeText), to, s.repo.Alias(to)) //nolint:gosec // safeText is escaped with html.EscapeString
		return msg.GetId(), s.sendData(data, to)
	}

	id, err := s.SaveText(text, to)
	if err != nil {
		return id, err
	}
	_ = s.Deliver([]byte(id))
	return id, nil
}

// SetReaction attaches a reaction code to the message at to. The reaction state
// is stored with the target message, while the REACTION control goes through the
// durable outgoing queue and is filtered from the history. Only the peer's
// messages are a valid target: a user cannot react to the messages they sent.
func (s Service) SetReaction(msgID, code string, to types.GhostID) (string, error) {
	if err := s.checkContact(to); err != nil {
		return "", err
	}
	if err := s.checkReactionTarget(msgID); err != nil {
		return "", err
	}
	return s.sendReaction(msgID, code, to)
}

// ToggleReaction sets code on the message at to, or removes the user's current
// reaction when code is already set. A chip click uses it as a toggle.
func (s Service) ToggleReaction(msgID, code string, to types.GhostID) (string, error) {
	if err := s.checkContact(to); err != nil {
		return "", err
	}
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

// sendReaction stores the reaction state and queues a REACTION control. The
// queue worker delivers the control, so a reaction made while the peer is
// offline reaches it when it appears online.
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
	if err := s.save(msg, data, to); err != nil {
		return msg.GetId(), err
	}
	return msg.GetId(), nil
}

// removeReaction deletes the user's reaction locally and queues a
// REACTION_DELETE control for the peer.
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
	if err := s.save(msg, data, to); err != nil {
		return msg.GetId(), err
	}
	return msg.GetId(), nil
}

// DeleteMessage wipes a locally stored message. An outgoing message that may
// already have reached the peer also queues a DELETE control message; a message
// that never left the outgoing queue, and any incoming message removed locally,
// is wiped without network traffic. The returned ID is the DELETE message ID, or
// empty when nothing has to be sent.
func (s Service) DeleteMessage(msgID string, to types.GhostID) (string, error) {
	if s.store == nil {
		return "", errors.New("message store is nil")
	}
	if err := s.checkContact(to); err != nil {
		return "", err
	}

	deletion, err := messages.Delete(s.store, msgID, nil)
	switch {
	case errors.Is(err, messages.ErrDeleted):
		return "", nil
	case errors.Is(err, messages.ErrNotSent):
		s.notifyDeleted(deletion, to)
		return "", nil
	case err != nil:
		logger.Warn("failed to delete message", "msgID", msgID, "to", s.repo.Alias(to), "error", err)
		return "", fmt.Errorf("failed to delete message: %w", err)
	}
	s.notifyDeleted(deletion, to)

	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_DELETE, msgID)
	data, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	if err := s.save(msg, data, to); err != nil {
		return msg.GetId(), err
	}
	return msg.GetId(), nil
}

// notifyDeleted replaces the wiped row in the open chat.
func (s Service) notifyDeleted(deletion messages.Deletion, to types.GhostID) {
	alias := s.repo.Alias(to)
	if alias == "" {
		alias = string(to)
	}
	s.notify.NotifyDeleted(
		deletion.MessageID,
		to,
		alias,
		deletion.Timestamp,
		deletion.SenderID == s.fromID,
	)
}

// EditMessage replaces the payload of a message the local user sent. The
// stored body is updated first, then an EDIT control message is queued for the
// peer. A message that never left the queue is only updated in place; the
// returned ID wakes its original queue entry instead of an EDIT.
func (s Service) EditMessage(msgID string, payload *protocol.GhostMessage, to types.GhostID) (string, error) {
	if s.store == nil {
		return "", errors.New("message store is nil")
	}
	if err := s.checkContact(to); err != nil {
		return "", err
	}

	edited, err := messages.Edit(s.store, msgID, payload, s.fromID)
	switch {
	case errors.Is(err, messages.ErrNotSent):
		s.notifyEdited(edited, to)
		return msgID, nil
	case err != nil:
		logger.Warn("failed to edit message", "msgID", msgID, "to", s.repo.Alias(to), "error", err)
		s.notify.NotifyAlert(err.Error())
		return "", fmt.Errorf("failed to edit message: %w", err)
	}
	s.notifyEdited(edited, to)

	replacement, err := messages.EditPayload(payload)
	if err != nil {
		return "", err
	}
	msg := protocol.NewEditMessage(s.fromID, msgID, replacement)
	data, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	if err := s.save(msg, data, to); err != nil {
		return msg.GetId(), err
	}
	return msg.GetId(), nil
}

// notifyEdited replaces the edited row in the open chat.
func (s Service) notifyEdited(msg messages.Message, to types.GhostID) {
	alias := s.repo.Alias(to)
	if alias == "" {
		alias = string(to)
	}
	s.notify.NotifyEdited(msg, alias)
}

// SaveRawHTML stores an HTML message in the outgoing queue.
func (s Service) SaveRawHTML(html string, to types.GhostID) (string, error) {
	// todo: outgoing HTML is sent unsanitized (recipients sanitize it, but the
	// local UI shows the raw html too); sanitize or clearly document the trust
	// boundary for bot HTML.
	safeText := strings.ReplaceAll(html, "\n", "")
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_HTML, safeText)
	data, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	if err := s.save(msg, data, to); err != nil {
		return msg.GetId(), err
	}
	s.notify.NotifySend(msg.GetId(), safeText, to, s.repo.Alias(to))
	return msg.GetId(), nil
}

// SendRawHTML stores an HTML message and attempts delivery immediately.
func (s Service) SendRawHTML(html string, to types.GhostID) (string, error) {
	if s.store == nil {
		safeText := strings.ReplaceAll(html, "\n", "")
		msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_HTML, safeText)
		data, err := s.marshal(msg, to)
		if err != nil {
			return msg.GetId(), err
		}
		if err := s.checkContact(to); err != nil {
			return msg.GetId(), err
		}
		s.notify.NotifySend(msg.GetId(), safeText, to, s.repo.Alias(to))
		return msg.GetId(), s.sendData(data, to)
	}

	id, err := s.SaveRawHTML(html, to)
	if err != nil {
		return id, err
	}
	_ = s.Deliver([]byte(id))
	return id, nil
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

// SaveImage stores an image message in the outgoing queue.
func (s Service) SaveImage(data []byte, title string, to types.GhostID) (string, error) {
	msg := protocol.NewBlobMessage(s.fromID, protocol.GhostMessage_IMAGE, data, title)
	payload, err := s.marshal(msg, to)
	if err != nil {
		return msg.GetId(), err
	}
	if err := s.save(msg, payload, to); err != nil {
		return msg.GetId(), err
	}
	bs64 := base64.StdEncoding.EncodeToString(data)
	s.notify.NotifySendImage(msg.GetId(), bs64, title, to, s.repo.Alias(to))
	return msg.GetId(), nil
}

// SendImage stores an image message and attempts delivery immediately.
func (s Service) SendImage(data []byte, title string, to types.GhostID) {
	if s.store == nil {
		msg := protocol.NewBlobMessage(s.fromID, protocol.GhostMessage_IMAGE, data, title)
		payload, err := s.marshal(msg, to)
		if err != nil {
			return
		}
		if err := s.checkContact(to); err != nil {
			return
		}
		bs64 := base64.StdEncoding.EncodeToString(data)
		s.notify.NotifySendImage(msg.GetId(), bs64, title, to, s.repo.Alias(to))
		_ = s.sendData(payload, to)
		return
	}

	id, err := s.SaveImage(data, title, to)
	if err != nil {
		return
	}
	_ = s.Deliver([]byte(id))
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

// SendEditAck confirms delivery of an EDIT control.
func (s Service) SendEditAck(msgID string, to types.GhostID) error {
	msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_EDIT_ACK, msgID)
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
