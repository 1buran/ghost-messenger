package sse

import (
	"bytes"
	"html/template"
	"log/slog"
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// SSEMEssageBus is the shared output channel consumed by /events clients (the
// Android app and the web client). The SSEMessage model forwards dispatcher
// messages into this channel.
var SSEMEssageBus = make(chan SSEMessage, 100)

// Bus is the SSE implementation of the UI notification contracts declared by
// the consumer packages (chat, messages, ui). Every notification is sent into
// the core dispatcher as an SSEMessage; the SSEMessage model forwards it to the
// shared channel. Log records take a separate, ordered path: see NotifyLog.
type Bus struct {
	dispatcher *core.Dispatcher

	// appMessageListener is the side channel incoming messages are announced
	// on, apart from the UI frames. Native apps — Android and the Wails-based
	// desktop shell — install it to raise notifications; a plain web client
	// leaves it nil.
	appMessageListener AppMessageListener
}

// AppMessageListener receives a plain-text preview of every incoming message
// for a native app: the Android app shows it in the notification shade and the
// Wails-based desktop app as an OS notification, apart from the UI frames; a
// plain web client installs no listener.
type AppMessageListener interface {
	OnIncomingMessage(alias, text string, peer types.GhostID)
}

// NewBus returns a Bus that publishes through the given dispatcher. The
// dispatcher must have the SSEMessage model registered (see SSEMessage.Update).
func NewBus(dispatcher *core.Dispatcher) *Bus {
	return &Bus{dispatcher: dispatcher}
}

// SetAppMessageListener installs the app listener incoming messages are
// announced to, or clears it with nil. It must be called before the dispatcher
// starts, so the field needs no synchronization.
func (b *Bus) SetAppMessageListener(listener AppMessageListener) {
	b.appMessageListener = listener
}

type SSEMessageType string

const (
	RecvMsg SSEMessageType = "In"
	SendMsg SSEMessageType = "Out"
	ErroMsg SSEMessageType = "Error"
	WarnMsg SSEMessageType = "Warn"
	AlrtMsg SSEMessageType = "Alert"
	TechMsg SSEMessageType = "Tech"
	MeetMsg SSEMessageType = "Meet"
	InfoMsg SSEMessageType = "Info"
	SubsMsg SSEMessageType = "Subs"
	UnsbMsg SSEMessageType = "Unsub"
	SpecMsg SSEMessageType = "Spec"
	// AcknMsg marks a message acknowledgment.
	AcknMsg SSEMessageType = "Ack"
	// ReactMsg attaches one participant's reaction code to a message.
	ReactMsg SSEMessageType = "React"
	// ReactDelMsg removes one participant's reaction from a message.
	ReactDelMsg SSEMessageType = "ReactDel"
	// FailMsg marks an outgoing message whose send attempt failed.
	FailMsg SSEMessageType = "Failed"
	// DeleteMsg asks the client to wipe the rendered payload of a message.
	DeleteMsg SSEMessageType = "Delete"
	// EditMsg asks the client to replace the rendered payload of a message.
	EditMsg SSEMessageType = "Edit"
	// FileProgressMsg replaces one FILE progress bar out of band.
	FileProgressMsg SSEMessageType = "FileProgress"
	// FileReadyMsg replaces an incoming FILE card after its file is stored.
	FileReadyMsg SSEMessageType = "FileReady"
	// PairedMsg replaces the pairing status with a success line.
	PairedMsg SSEMessageType = "Paired"
	// PairFailedMsg replaces the pairing status with a failure line.
	PairFailedMsg SSEMessageType = "PairFailed"
	// DevicesMsg asks the Settings device list to reload.
	DevicesMsg SSEMessageType = "Devices"
	// SyncContactsMsg reports that the initial contact snapshot is still pending.
	SyncContactsMsg SSEMessageType = "Sync-Contacts"
	// SyncContactsDoneMsg reports that the initial contact snapshot was applied.
	SyncContactsDoneMsg SSEMessageType = "Sync-Contacts-Done"
	// SyncContactsMergedMsg asks the roster to reload after a contact state was
	// merged outside the initial snapshot flow.
	SyncContactsMergedMsg SSEMessageType = "Sync-Contacts-Merged"
	// SyncMessagesMsg asks an open chat to append new history rows after
	// replication. It is not for state mutations: EDIT, DELETE, REACTION and ACK
	// already change rendered rows and are sent as direct OOB frames instead.
	SyncMessagesMsg SSEMessageType = "Sync-Messages"
	// SyncStageMsg replaces the onboarding stage timeline.
	SyncStageMsg SSEMessageType = "Sync-Stage"
	// RevokedMsg tells the UI that this device was cancelled and must stop.
	RevokedMsg SSEMessageType = "Revoked"

	// PresenceMsg carries one rendered contact row; the row uses an htmx
	// out-of-band swap to replace its existing #peer-<id> element.
	PresenceMsg SSEMessageType = "Presence"
	// NearbyMsg carries the full inner HTML of the NEARBY list.
	NearbyMsg SSEMessageType = "Nearby"

	// PromptMeetMsg asks the client to show the accept/cancel prompt for a
	// MEET from an unknown peer. Prompt events ask the client to show a modal and
	// wait for the user's decision; the payload is the prompt HTML.
	PromptMeetMsg SSEMessageType = "PromptMeet"
)

// Sync stage completion counters used by the onboarding timeline.
const (
	SyncStagePaired       = 1
	SyncStageContacts     = 2
	SyncStageContactCerts = 3
	SyncStageMessages     = 4
	SyncStageDone         = 5
)

type SSEMessage struct {
	Type SSEMessageType
	Text []byte
}

var buffers = sync.Pool{
	New: func() any {
		b := new(bytes.Buffer)
		b.Grow(1024)
		return b
	},
}

func (m SSEMessage) Bytes() []byte {
	buf := buffers.Get().(*bytes.Buffer)
	defer buffers.Put(buf)

	buf.Reset()

	buf.WriteString("event: ")
	buf.WriteString(string(m.Type))
	buf.WriteByte('\n')

	// An HTML frame is multiline, and every line of an SSE event has to carry
	// its own "data:" prefix: clients ignore the lines that do not.
	for line := range bytes.SplitSeq(m.Text, []byte("\n")) {
		buf.WriteString("data: ")
		buf.Write(line)
		buf.WriteByte('\n')
	}

	// marker of end SSE data packet:
	buf.WriteByte('\n')

	// make copy to prevent mess of data cos we used sync.Pool
	res := make([]byte, buf.Len())
	copy(res, buf.Bytes())
	return res
}

func (b *Bus) NotifyRecv(msgID, from string, text any, peer types.GhostID) {
	b.dispatcher.Dispatch(SSEMessage{Type: RecvMsg, Text: htmlpart.MessageFrom(msgID, text, peer, from, time.Now(), "")})
}

func (b *Bus) NotifyRecvHTML(msgID, from, text string, peer types.GhostID) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageHTMLFrom(msgID, template.HTML(Sanitize(text)), peer, from, time.Now(), "")}) //nolint:gosec // text is sanitized with bluemonday
}

func (b *Bus) NotifyImage(msgID, from, bs64, title string, peer types.GhostID) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageImageFrom(msgID, bs64, title, peer, from, time.Now(), "")})
}

// NotifyFile renders an incoming FILE row; the row carries the transfer
// progress as it is known at the moment of the frame.
func (b *Bus) NotifyFile(file htmlpart.File, from string, peer types.GhostID) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageFileFrom(file, peer, from, time.Now(), "")})
}

// NotifySendFile renders an outgoing FILE row in the open chat.
func (b *Bus) NotifySendFile(file htmlpart.File, to types.GhostID, alias string) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: SendMsg, Text: htmlpart.MessageFileTo(file, to, alias, time.Now(), false, false, "")})
}

// NotifyFileProgress replaces the progress bar of a FILE row.
func (b *Bus) NotifyFileProgress(id string, percent int) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: FileProgressMsg, Text: htmlpart.MessageFileProgress(id, percent)})
}

// NotifyFileReady replaces an incoming FILE card after its file is stored.
func (b *Bus) NotifyFileReady(file htmlpart.File) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: FileReadyMsg, Text: htmlpart.MessageFileReady(file)})
}

// NotifyIncomingMessage announces an incoming message to the native listener
// alone. Unlike the other notifications it is not a UI frame, so it goes
// straight to the listener and never reaches the SSE bus: a notification shows a
// single plain-text line, not the markup the UI renders.
func (b *Bus) NotifyIncomingMessage(alias, text string, peer types.GhostID) {
	if b.appMessageListener == nil {
		return
	}
	b.appMessageListener.OnIncomingMessage(alias, previewText(text), peer)
}

func (b *Bus) NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: SendMsg, Text: htmlpart.MessageImageTo(msgID, bs64, title, to, alias, time.Now(), false, false, "")})
}

func (b *Bus) NotifySend(msgID string, text any, to types.GhostID, alias string) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: SendMsg, Text: htmlpart.MessageTo(msgID, text, to, alias, time.Now(), false, false, "")})
}

func (b *Bus) NotifyMeet(text string) {
	b.dispatcher.Dispatch(SSEMessage{Type: MeetMsg, Text: htmlpart.MessageMeet(text)})
}

// NotifyMeetRequest publishes the modal that asks whether to accept a MEET from
// an unknown peer.
func (b *Bus) NotifyMeetRequest(peer types.GhostID, alias string) {
	b.dispatcher.Dispatch(SSEMessage{Type: PromptMeetMsg, Text: htmlpart.MeetRequest(peer, alias)})
}

func (b *Bus) NotifySubscribe(text string) {
	b.dispatcher.Dispatch(SSEMessage{Type: MeetMsg, Text: htmlpart.MessageSubscribe(text)})
}

func (b *Bus) NotifyUnsubscribe(text string) {
	b.dispatcher.Dispatch(SSEMessage{Type: MeetMsg, Text: htmlpart.MessageUnsubscribe(text)})
}

func (b *Bus) NotifyPresence(text []byte) {
	b.dispatcher.Dispatch(SSEMessage{Type: PresenceMsg, Text: text})
}

func (b *Bus) NotifyNearby(text []byte) {
	b.dispatcher.Dispatch(SSEMessage{Type: NearbyMsg, Text: text})
}

func (b *Bus) NotifyAlert(text string) {
	b.dispatcher.Dispatch(SSEMessage{Type: AlrtMsg, Text: htmlpart.MessageAlert(text)})
}

func (b *Bus) NotifyInfo(text string) {
	b.dispatcher.Dispatch(SSEMessage{Type: InfoMsg, Text: htmlpart.MessageInfo(text)})
}

// NotifyRevoked tells the UI that this device was cancelled. The node closes
// immediately after this frame, so the client must reload into the terminal
// screen instead of making another request.
func (b *Bus) NotifyRevoked() {
	b.dispatcher.Dispatch(SSEMessage{Type: RevokedMsg, Text: []byte("revoked")})
}

// SyncStage replaces the onboarding timeline with one completed stage.
func (b *Bus) SyncStage(completed int, detail string) {
	b.dispatcher.Dispatch(SSEMessage{Type: SyncStageMsg, Text: htmlpart.SyncStages(completed, detail)})
}

// PairingSucceeded replaces the pairing status with the success line.
func (b *Bus) PairingSucceeded(types.PeerID) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: PairedMsg,
		Text: htmlpart.TransientStatus("Devices paired", "ok"),
	})
}

// ContactsStatus reports the initial contact sync state to the UI. The
// pending event starts step two; the synced event lets the onboarding screen
// finish and the startup gate reload into the application.
func (b *Bus) ContactsStatus(synced bool) {
	if synced {
		b.dispatcher.Dispatch(SSEMessage{
			Type: SyncContactsDoneMsg,
			Text: htmlpart.ContactsSynced(),
		})
		return
	}
	b.dispatcher.Dispatch(SSEMessage{
		Type: SyncContactsMsg,
		Text: htmlpart.Status("Step 2. Syncing contacts...", "pending"),
	})
}

// ContactsMerged asks the roster to reload after a contact state was merged.
// It carries no payload; the roster endpoint renders the current state.
func (b *Bus) ContactsMerged() {
	b.dispatcher.Dispatch(SSEMessage{Type: SyncContactsMergedMsg})
}

// PairingFailed replaces the pairing status with the failure line.
func (b *Bus) PairingFailed(types.PeerID) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: PairFailedMsg,
		Text: htmlpart.Status("Pairing failed", "error"),
	})
}

// SyncMessages asks the open history view to reload after synced events.
func (b *Bus) SyncMessages(peer types.GhostID) {
	b.dispatcher.Dispatch(SSEMessage{Type: SyncMessagesMsg, Text: []byte(peer)})
}

// Devices asks the settings device list to reload.
func (b *Bus) Devices() {
	b.dispatcher.Dispatch(SSEMessage{Type: DevicesMsg})
}

func (b *Bus) NotifyAck(messageID string) {
	b.dispatcher.Dispatch(SSEMessage{Type: AcknMsg, Text: []byte(messageID)})
}

// NotifyReaction attaches from's reaction code to the message. The payload is
// msgID|from|code|emoji: code comes from the fixed palette and emoji is its
// fully-qualified Unicode glyph, so the client needs no copy of the palette to
// render a live reaction.
func (b *Bus) NotifyReaction(messageID, from, code string) {
	reaction, ok := domain.ReactionByCode(code)
	if !ok {
		return
	}

	data := make([]byte, 0, len(messageID)+len(from)+len(code)+len(reaction.Emoji)+3)
	data = append(data, messageID...)
	data = append(data, '|')
	data = append(data, from...)
	data = append(data, '|')
	data = append(data, code...)
	data = append(data, '|')
	data = append(data, reaction.Emoji...)
	b.dispatcher.Dispatch(SSEMessage{Type: ReactMsg, Text: data})
}

// NotifyReactionDelete removes from's reaction from the message. The payload is
// msgID|from.
func (b *Bus) NotifyReactionDelete(messageID, from string) {
	data := make([]byte, 0, len(messageID)+len(from)+1)
	data = append(data, messageID...)
	data = append(data, '|')
	data = append(data, from...)
	b.dispatcher.Dispatch(SSEMessage{Type: ReactDelMsg, Text: data})
}

// NotifyFailed marks the outgoing message whose last send attempt failed, so
// the UI can paint its left rail with the alert red.
func (b *Bus) NotifyFailed(messageID string) {
	b.dispatcher.Dispatch(SSEMessage{Type: FailMsg, Text: []byte(messageID)})
}

// NotifyDeleted replaces the rendered message row with the deleted placeholder;
// the row uses an htmx out-of-band swap to replace its existing #msg-<id>.
func (b *Bus) NotifyDeleted(messageID string, peer types.GhostID, alias string, ts time.Time, outgoing bool) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: DeleteMsg,
		Text: htmlpart.MessageDeletedOOB(messageID, peer, alias, ts, outgoing),
	})
}

// NotifySpec publishes the server-rendered command menu of a bot as an
// out-of-band swap over the Spec SSE event. A nil or invalid spec replaces the
// menu with an empty one; the peer selector keeps the swap from touching
// another open chat.
func (b *Bus) NotifySpec(peer types.GhostID, spec []byte) {
	manifest, err := protocol.UnmarshalBotManifest(spec)
	if err != nil {
		manifest = nil
	}
	b.dispatcher.Dispatch(SSEMessage{
		Type: SpecMsg,
		Text: htmlpart.BotMenu(peer, manifest, true),
	})
}

// logFrame renders a log record into the frame the UI log tab shows.
func logFrame(level slog.Level, text string) SSEMessage {
	switch {
	case level >= slog.LevelError:
		return SSEMessage{Type: ErroMsg, Text: htmlpart.MessageError(text)}
	case level >= slog.LevelWarn:
		return SSEMessage{Type: WarnMsg, Text: htmlpart.MessageWarn(text)}
	default:
		return SSEMessage{Type: TechMsg, Text: htmlpart.MessageTech(text)}
	}
}

// logSendTimeout bounds how long a record waits for room in the shared channel.
// Without the bound a stalled consumer would keep log producers blocked for as
// long as it stays stalled.
const logSendTimeout = 2 * time.Second

// NotifyLog renders a log record into a Tech, Warn or Error frame and enqueues
// it directly into the shared channel, bypassing the dispatcher. Logs are
// diagnostics, not domain events: the dispatcher runs effects in separate
// goroutines, which reorders frames, and a log tab has to keep the order.
//
// When the buffer is full the record waits for room, but never longer than
// logSendTimeout: a consumer that is behind (or a UI that is not connected yet)
// must not slow the node down, so the record is dropped after the timeout.
// It is meant to be used as the sink of the logging package.
//
// note: for prevent order and get max performance log messages should bypass dispatcher
// note: that's why we send them directly to channel
func NotifyLog(level slog.Level, text string) {
	notifyLog(level, text, logSendTimeout)
}

// notifyLog is NotifyLog with the timeout injected, so tests do not wait for the
// production value.
func notifyLog(level slog.Level, text string, timeout time.Duration) {
	frame := logFrame(level, text)

	select {
	case SSEMEssageBus <- frame: // normal case: a consumer pulls messages fast
		return
	default: // the buffer is full, a consumer is getting slow down or freeze
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case SSEMEssageBus <- frame:
	case <-timer.C: // the UI is not keeping up; drop rather than stall the node
	}
}
