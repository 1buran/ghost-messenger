// Package messages owns the message domain: it routes incoming protocol
// messages to per-type handlers and stores the chat history.
package messages

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/microcosm-cc/bluemonday"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/handshake"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

var strictPolicy = bluemonday.StrictPolicy()

// logger is the package logger: history failures go to the console and to the
// UI log tab.
var logger = logging.New("messages")

// roster is the contact state used by message handlers.
type roster interface {
	Alias(id types.GhostID) string
	Saved(id types.GhostID) bool
	SetAlias(id types.GhostID, alias string)
	SetBot(id types.GhostID)
	JoinRoom(room string)
	ExitRoom(room string)
	DeleteBotSpec(id types.GhostID)
	UpdateBotSpec(id types.GhostID, bs64 []byte)
}

// notifier is the UI notification contract used by message handlers.
type notifier interface {
	NotifyRecv(msgID, from string, text any, peer types.GhostID)
	NotifyRecvHTML(msgID, from, text string, peer types.GhostID)
	NotifyImage(msgID, from, bs64, title string, peer types.GhostID)
	// NotifyForwardFrom renders a forwarded message: the note is the attribution
	// line, and inner is the content-only source message.
	NotifyForwardFrom(msgID, from, note string, inner *protocol.GhostMessage, peer types.GhostID)
	// NotifyIncomingMessage announces an incoming message to the native app
	// (Android's notification shade or the desktop's OS notifications), apart
	// from the UI frame that renders it: it carries the body as it arrived, not
	// the markup.
	NotifyIncomingMessage(alias, text string, peer types.GhostID)
	NotifyMeet(text string)
	// NotifyMeetRequest asks the user to accept a MEET from an unknown peer.
	NotifyMeetRequest(peer types.GhostID, alias string)
	NotifySubscribe(text string)
	NotifyUnsubscribe(text string)
	// NotifyReaction attaches from's reaction code to the message.
	NotifyReaction(messageID, from, code string)
	// NotifyReactionDelete removes from's reaction from the message.
	NotifyReactionDelete(messageID, from string)
	// NotifyDeleted replaces the message row with the deleted placeholder.
	NotifyDeleted(msgID string, peer types.GhostID, alias string, ts time.Time, outgoing bool)
	// NotifyEdited replaces the message row with its edited payload.
	NotifyEdited(msg Message, alias string)
	NotifyAck(messageID string)
	// NotifySpec publishes the marshaled manifest of a bot; a nil payload tells
	// the client the manifest is gone and replaces its menu with an empty one.
	NotifySpec(peer types.GhostID, spec []byte)
	NotifyInfo(text string)
}

// rmbotConfirmer marks a staged contact removal as confirmed by the peer.
type rmbotConfirmer interface {
	Confirm(id types.GhostID) bool
}

// messageState is the stored state the router changes: it loads stored
// messages, wipes deleted payloads, replaces edited ones and marks outgoing
// messages delivered.
type messageState interface {
	RawMessage(id []byte) ([]byte, error)
	Message(id []byte) (Message, error)
	MarkMessageDeleted(id, data []byte) error
	DeferMessageDelete(id []byte) error
	MarkMessageEdited(id, data []byte) error
	MarkMessageDelivered(id []byte, from types.GhostID) error
	MarkEditDelivered(id []byte, from types.GhostID) error
}

// fileRepo removes local file transfer data when a remote DELETE wipes a FILE
// message. It must run before the message body is wiped.
type fileRepo interface {
	Delete(fileID string) error
}

// meeter owns the MEET handshake. Every protocol event has its own method, so
// neither the router nor the service has to infer a meaning from local state.
type meeter interface {
	PeerRequested(from types.GhostID, node types.PeerID, alias string) (handshake.RequestResult, error)
	PeerAccepted(from types.GhostID, node types.PeerID, alias string) (bool, error)
	PeerDeclined(from types.GhostID, node types.PeerID) (bool, error)
	PeerDelivered(from types.GhostID, node types.PeerID) error
	PeerUpdated(from types.GhostID, alias string) (bool, error)
	Pending(node types.PeerID) bool
}

// Router routes incoming messages to the domain services and the UI. It also
// applies ACKs to outgoing messages. It implements core.Model.
type Router struct {
	roster roster
	notify notifier
	rmbot  rmbotConfirmer
	meet   meeter
	state  messageState
	files  fileRepo
}

// NewRouter returns a Router with the dependencies the handlers need. files is
// optional: nil disables local file cleanup on remote DELETE.
func NewRouter(roster roster, notify notifier, rmbot rmbotConfirmer, meet meeter, state messageState, files fileRepo) (*Router, error) {
	switch {
	case roster == nil:
		return nil, errors.New("roster is nil")
	case notify == nil:
		return nil, errors.New("notify is nil")
	case rmbot == nil:
		return nil, errors.New("rmbot is nil")
	case meet == nil:
		return nil, errors.New("meet is nil")
	case state == nil:
		return nil, errors.New("message state is nil")
	}
	return &Router{
		roster: roster,
		notify: notify,
		rmbot:  rmbot,
		meet:   meet,
		state:  state,
		files:  files,
	}, nil
}

// Update implements core.Model.
func (r *Router) Update(msg core.Msg) core.Effect {
	in, ok := msg.(*protocol.Incoming)
	if !ok || in == nil || in.Message == nil {
		return nil
	}
	return r.dispatch(in)
}

func (r *Router) dispatch(in *protocol.Incoming) core.Effect {
	msg := in.Message
	from := msg.SenderID()
	node := types.PeerID(in.Peer.String())

	// An unknown peer may only start or answer a handshake, announce a bot spec
	// or manifest, or acknowledge a message we sent. A peer we invited to meet
	// may also answer with its device list and messages while the request is
	// pending: the answer and the contact appear together.
	if !r.roster.Saved(from) && !protocol.AllowedFromUnknown(msg.GetType()) && !r.meet.Pending(node) {
		logger.Warn("dropped message from an unknown peer", "peer", from, "type", msg.GetType().String())
		return nil
	}

	switch msg.GetType() {
	case protocol.GhostMessage_MEET_REQUEST:
		return r.handlePeerRequested(msg, node)
	case protocol.GhostMessage_MEET_ACCEPT:
		return r.handlePeerAccepted(msg, node)
	case protocol.GhostMessage_MEET_DECLINE:
		return r.handlePeerDeclined(msg, node)
	case protocol.GhostMessage_MEET_UPDATE:
		return r.handlePeerUpdated(msg)
	case protocol.GhostMessage_MEET_ACK:
		return r.handleMeetAck(msg, node)
	case protocol.GhostMessage_BOT:
		return r.handleSpec(msg)
	case protocol.GhostMessage_ACK:
		return r.handleAck(msg)
	case protocol.GhostMessage_EDIT_ACK:
		return r.handleEditAck(msg)
	case protocol.GhostMessage_TEXT:
		return r.handleText(msg)
	case protocol.GhostMessage_HTML:
		return r.handleHTML(msg)
	case protocol.GhostMessage_IMAGE:
		return r.handleImage(msg)
	case protocol.GhostMessage_SUBSCRIBE:
		return r.handleSubscribe(msg)
	case protocol.GhostMessage_UNSUBSCRIBE:
		return r.handleUnsubscribe(msg)
	case protocol.GhostMessage_FORWARD:
		return r.handleForward(msg)
	case protocol.GhostMessage_REACTION:
		return r.handleReaction(msg)
	case protocol.GhostMessage_REACTION_DELETE:
		return r.handleReactionDelete(msg)
	case protocol.GhostMessage_DELETE:
		return r.handleDelete(msg)
	case protocol.GhostMessage_EDIT:
		return r.handleEdit(msg)
	}
	return nil
}

func (r *Router) handleText(msg *protocol.GhostMessage) core.Effect {
	from := msg.SenderID()
	alias := r.roster.Alias(from)
	return func() core.Msg {
		r.notify.NotifyRecv(msg.GetId(), alias, htmlpart.RenderText(msg.GetText()), from)
		r.notify.NotifyIncomingMessage(alias, msg.GetText(), from)
		return nil
	}
}

func (r *Router) handleReaction(msg *protocol.GhostMessage) core.Effect {
	msgID, code := msg.GetText(), string(msg.GetBlob())
	if !domain.IsUUID(msgID) || !domain.IsReactionCode(code) {
		return nil
	}
	from := msg.SenderID()
	return func() core.Msg {
		r.notify.NotifyReaction(msgID, string(from), code)
		return nil
	}
}

func (r *Router) handleReactionDelete(msg *protocol.GhostMessage) core.Effect {
	msgID := msg.GetText()
	if !domain.IsUUID(msgID) {
		return nil
	}
	from := msg.SenderID()
	return func() core.Msg {
		r.notify.NotifyReactionDelete(msgID, string(from))
		return nil
	}
}

// handleDelete wipes a message at the chat peer's request. Either participant
// may delete any message of the conversation, so the deletion applies to both
// copies. A target of another chat is ignored; a missing target is tombstoned
// so a later copy cannot reappear.
func (r *Router) handleDelete(msg *protocol.GhostMessage) core.Effect {
	msgID := msg.GetText()
	if !domain.IsUUID(msgID) {
		return nil
	}
	from := msg.SenderID()
	return func() core.Msg {
		outgoing := false
		target, err := r.state.Message([]byte(msgID))
		switch {
		case err == nil:
			if target.Peer != from {
				logger.Warn("ignored delete from another chat", "id", msgID, "peer", from)
				return nil
			}
			outgoing = target.Direction == Outgoing
		case errors.Is(err, ErrDeleted), errors.Is(err, ErrNotFound):
			// A duplicate delete or a request ahead of the target.
		default:
			logger.Warn("failed to load deleted message", "id", msgID, "error", err)
			return nil
		}

		if r.files != nil && checkDelete(r.state, msgID) == nil {
			if err := r.files.Delete(msgID); err != nil {
				logger.Warn("failed to delete local file", "id", msgID, "error", err)
			}
		}
		deletion, err := Delete(r.state, msgID)
		if err == nil || errors.Is(err, ErrNotSent) {
			alias := r.roster.Alias(from)
			if alias == "" {
				alias = string(from)
			}
			r.notify.NotifyDeleted(deletion.MessageID, from, alias, deletion.Timestamp, outgoing)
			return nil
		}

		switch {
		case errors.Is(err, ErrDeleted):
			// A duplicate DELETE is already applied.
		case errors.Is(err, ErrNotFound):
			if derr := r.state.DeferMessageDelete([]byte(msgID)); derr != nil {
				logger.Warn("failed to defer message delete", "id", msgID, "error", derr)
			}
			logger.Debug("deleted message is not stored", "id", msgID, "peer", from)
		default:
			logger.Warn("failed to delete message", "id", msgID, "error", err)
		}
		return nil
	}
}

// handleEdit replaces a message payload at its author's request. A missing
// target is ignored: the peer may edit before this node stored the original.
func (r *Router) handleEdit(msg *protocol.GhostMessage) core.Effect {
	msgID := msg.GetText()
	if !domain.IsUUID(msgID) {
		return nil
	}
	replacement, err := EditContent(msg.GetBlob())
	if err != nil {
		logger.Warn("failed to decode edit", "id", msgID, "error", err)
		return nil
	}
	from := msg.SenderID()
	return func() core.Msg {
		edited, err := Edit(r.state, msgID, replacement, from)
		if err == nil || errors.Is(err, ErrNotSent) {
			alias := r.roster.Alias(from)
			if alias == "" {
				alias = string(from)
			}
			// A peer edits only its own message, so the row is incoming.
			r.notify.NotifyEdited(edited, alias)
			return nil
		}

		switch {
		case errors.Is(err, ErrDeleted):
			// A deleted message cannot be edited again.
		case errors.Is(err, ErrNotFound):
			logger.Debug("edited message is not stored", "id", msgID, "peer", from)
		case errors.Is(err, ErrSenderMismatch):
			logger.Warn("ignored edit from a wrong peer", "id", msgID, "peer", from)
		default:
			logger.Warn("failed to edit message", "id", msgID, "error", err)
		}
		return nil
	}
}

func (r *Router) handleHTML(msg *protocol.GhostMessage) core.Effect {
	from := msg.SenderID()
	alias := r.roster.Alias(from)
	return func() core.Msg {
		r.notify.NotifyRecvHTML(msg.GetId(), alias, msg.GetText(), from)
		r.notify.NotifyIncomingMessage(alias, msg.GetText(), from)
		return nil
	}
}

func (r *Router) handleImage(msg *protocol.GhostMessage) core.Effect {
	bs64 := base64.StdEncoding.EncodeToString(msg.GetBlob())
	from := msg.SenderID()
	alias := r.roster.Alias(from)
	// The Android app has no image to show in a notification, so the title
	// carries it; a photo sent without a caption still has to say something.
	title := strings.TrimSpace(msg.GetText())
	if title == "" {
		title = "Photo"
	}
	return func() core.Msg {
		r.notify.NotifyImage(msg.GetId(), alias, bs64, msg.GetText(), from)
		r.notify.NotifyIncomingMessage(alias, title, from)
		return nil
	}
}

func (r *Router) handleForward(msg *protocol.GhostMessage) core.Effect {
	inner, err := ForwardInner(msg.GetBlob())
	if err != nil {
		logger.Warn("failed to decode forwarded message", "id", msg.GetId(), "error", err)
		return nil
	}

	note := NormalizeForwardNote(msg.GetText())
	from := msg.SenderID()
	alias := r.roster.Alias(from)

	// The notification shade has no markup, so an image without a caption still
	// has to say something. An HTML body is flattened by previewText there.
	preview := inner.GetText()
	if inner.GetType() == protocol.GhostMessage_IMAGE && strings.TrimSpace(preview) == "" {
		preview = "Photo"
	}

	return func() core.Msg {
		r.notify.NotifyForwardFrom(msg.GetId(), alias, note, inner, from)
		r.notify.NotifyIncomingMessage(alias, preview, from)
		return nil
	}
}

// meetAlias validates and sanitizes the alias carried by a MEET message.
func meetAlias(msg *protocol.GhostMessage) (string, bool) {
	if err := domain.ValidateAlias(msg.GetText()); err != nil {
		return "", false
	}
	return strings.TrimSpace(strictPolicy.Sanitize(msg.GetText())), true
}

// optionalMeetAlias returns the alias of a decline message, or an empty string.
func optionalMeetAlias(msg *protocol.GhostMessage) string {
	name := strings.TrimSpace(strictPolicy.Sanitize(msg.GetText()))
	if name == "" || domain.ValidateAlias(name) != nil {
		return ""
	}
	return name
}

func (r *Router) handlePeerRequested(msg *protocol.GhostMessage, node types.PeerID) core.Effect {
	name, ok := meetAlias(msg)
	if !ok {
		return nil
	}

	from := msg.SenderID()
	alias := r.roster.Alias(from)
	return func() core.Msg {
		result, err := r.meet.PeerRequested(from, node, name)
		if err != nil {
			logger.Fail("failed to handle the meet request", "peer", from, "error", err)
			return nil
		}

		switch result {
		case handshake.RequestStored:
			r.notify.NotifyMeetRequest(from, name)
		case handshake.RequestMutuallyAccepted:
			r.notify.NotifyMeet(name + " accepted your meet request")
		case handshake.RequestFromKnownContact:
			r.notify.NotifyMeet(fmt.Sprintf("%s changed name to %s", alias, name))
		}
		return nil
	}
}

func (r *Router) handlePeerAccepted(msg *protocol.GhostMessage, node types.PeerID) core.Effect {
	name, ok := meetAlias(msg)
	if !ok {
		return nil
	}

	from := msg.SenderID()
	return func() core.Msg {
		accepted, err := r.meet.PeerAccepted(from, node, name)
		if err != nil {
			logger.Fail("failed to handle the meet accept", "peer", from, "error", err)
			return nil
		}
		if accepted {
			r.notify.NotifyMeet(name + " accepted your meet request")
		}
		return nil
	}
}

func (r *Router) handlePeerDeclined(msg *protocol.GhostMessage, node types.PeerID) core.Effect {
	from := msg.SenderID()
	name := optionalMeetAlias(msg)
	if name == "" {
		name = r.roster.Alias(from)
	}

	return func() core.Msg {
		declined, err := r.meet.PeerDeclined(from, node)
		if err != nil {
			logger.Fail("failed to handle the meet decline", "peer", from, "error", err)
			return nil
		}
		if declined {
			r.notify.NotifyMeet(name + " declined your meet request")
		}
		return nil
	}
}

func (r *Router) handlePeerUpdated(msg *protocol.GhostMessage) core.Effect {
	name, ok := meetAlias(msg)
	if !ok {
		return nil
	}

	from := msg.SenderID()
	alias := r.roster.Alias(from)
	return func() core.Msg {
		updated, err := r.meet.PeerUpdated(from, name)
		if err != nil {
			logger.Fail("failed to handle the meet update", "peer", from, "error", err)
			return nil
		}
		if updated {
			r.notify.NotifyMeet(fmt.Sprintf("%s changed name to %s", alias, name))
		}
		return nil
	}
}

func (r *Router) handleSubscribe(msg *protocol.GhostMessage) core.Effect {
	if !domain.IsRoomName(msg.GetText()) {
		return nil
	}
	return func() core.Msg {
		r.roster.JoinRoom(msg.GetText())
		r.notify.NotifySubscribe("you are subscribed to " + msg.GetText())
		return nil
	}
}

func (r *Router) handleUnsubscribe(msg *protocol.GhostMessage) core.Effect {
	if !domain.IsRoomName(msg.GetText()) {
		return nil
	}
	from := msg.SenderID()
	return func() core.Msg {
		r.roster.ExitRoom(msg.GetText())
		r.roster.DeleteBotSpec(from)
		// A staged bot removal completes only after this acknowledgement: the
		// sweeper keeps sending /stop and deletes the stored contact once the
		// removal is confirmed here.
		r.rmbot.Confirm(from)
		// The manifest is gone, so the client has to drop its command menu back
		// to the base one (/start). An open chat keeps its own copy of the peer:
		// the roster refresh alone does not reach it, and without this the chat
		// keeps the commands of the bot that stopped.
		r.notify.NotifySpec(from, nil)
		r.notify.NotifyUnsubscribe("you are unsubscribed from " + msg.GetText())
		return nil
	}
}

// handleAck applies a delivery confirmation from the peer. The UI is notified
// only when the message was actually marked delivered.
func (r *Router) handleAck(msg *protocol.GhostMessage) core.Effect {
	if !domain.IsUUID(msg.GetText()) {
		return nil
	}
	messageID := msg.GetText()
	from := msg.SenderID()
	return func() core.Msg {
		err := r.state.MarkMessageDelivered([]byte(messageID), from)
		switch {
		case errors.Is(err, ErrNotFound):
			// The message may have been deleted with its conversation.
		case errors.Is(err, ErrSenderMismatch):
			logger.Warn("ignored ack from a wrong peer", "id", messageID, "peer", from)
		case err != nil:
			logger.Warn("failed to mark message delivered", "id", messageID, "error", err)
		default:
			r.notify.NotifyAck(messageID)
		}
		return nil
	}
}

// handleEditAck applies the ACK of an EDIT control. The control is marked
// delivered and its target row is released; the control itself has no UI row.
func (r *Router) handleEditAck(msg *protocol.GhostMessage) core.Effect {
	if !domain.IsUUID(msg.GetText()) {
		return nil
	}
	editID := msg.GetText()
	from := msg.SenderID()
	return func() core.Msg {
		err := r.state.MarkMessageDelivered([]byte(editID), from)
		switch {
		case errors.Is(err, ErrNotFound):
			// The EDIT control may have been deleted with its conversation.
		case errors.Is(err, ErrSenderMismatch):
			logger.Warn("ignored edit ack from a wrong peer", "id", editID, "peer", from)
		case err != nil:
			logger.Warn("failed to mark edit delivered", "id", editID, "error", err)
		default:
			r.notifyEditDelivered(editID, from)
		}
		return nil
	}
}

// notifyEditDelivered lights up the edited row when the ACK releases its EDIT
// control message. The EDIT body names the target message.
func (r *Router) notifyEditDelivered(messageID string, from types.GhostID) {
	raw, err := r.state.RawMessage([]byte(messageID))
	if err != nil {
		return
	}
	control := new(protocol.GhostMessage)
	if err := proto.Unmarshal(raw, control); err != nil {
		return
	}
	target := control.GetText()
	if control.GetType() != protocol.GhostMessage_EDIT || !domain.IsUUID(target) {
		return
	}

	err = r.state.MarkEditDelivered([]byte(target), from)
	switch {
	case errors.Is(err, ErrNotFound):
		// The edited message was removed while the EDIT was in flight.
	case errors.Is(err, ErrSenderMismatch):
		logger.Warn("ignored edit ack from a wrong peer", "id", target, "peer", from)
	case err != nil:
		logger.Warn("failed to mark edited message delivered", "id", target, "error", err)
	default:
		r.notify.NotifyAck(target)
	}
}

// handleMeetAck marks the outgoing MEET_REQUEST delivered. The request stays
// stored until accept, decline or the TTL.
func (r *Router) handleMeetAck(msg *protocol.GhostMessage, node types.PeerID) core.Effect {
	from := msg.SenderID()
	return func() core.Msg {
		if err := r.meet.PeerDelivered(from, node); err != nil {
			logger.Warn("failed to mark the meet request delivered", "peer", from, "error", err)
		}
		return nil
	}
}

// handleSpec applies a bot manifest frame. The blob carries a GhostBot frame;
// only MANIFEST is meaningful on the client side. The typed manifest is stored
// as its wire encoding, the form the contact snapshot and the menu share.
func (r *Router) handleSpec(msg *protocol.GhostMessage) core.Effect {
	from := msg.SenderID()
	frame := new(protocol.GhostBot)
	if err := proto.Unmarshal(msg.GetBlob(), frame); err != nil {
		logger.Warn("failed to decode the bot frame", "peer", from, "error", err)
		return nil
	}
	if frame.GetType() != protocol.GhostBot_MANIFEST {
		logger.Warn("ignored a non-manifest bot frame", "peer", from, "type", frame.GetType().String())
		return nil
	}
	manifest := frame.GetManifest()
	if err := protocol.ValidBotManifest(manifest); err != nil {
		logger.Warn("ignored an invalid bot manifest", "peer", from, "error", err)
		return nil
	}
	encoded, err := protocol.MarshalBotManifest(manifest)
	if err != nil {
		logger.Warn("failed to encode the bot manifest", "peer", from, "error", err)
		return nil
	}

	return func() core.Msg {
		// A valid specification is the sender declaring itself: mark it as a bot
		// here too, so the command menu shows up even when the peerstore has not
		// recorded the bot protocol for the peer.
		r.roster.SetBot(from)
		r.roster.UpdateBotSpec(from, encoded)
		r.notify.NotifySpec(from, encoded)
		r.notify.NotifyInfo("received bot specification")
		return nil
	}
}
