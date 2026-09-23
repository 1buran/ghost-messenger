package sse

import (
	"bytes"
	"html/template"
	"log/slog"
	"sync"

	"github.com/1buran/ghost-messenger/ghost/core"
	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/types"
)

// SSEMEssageBus is the shared output channel consumed by /events clients
// and by the bot SDK. The SSEMessage model forwards dispatcher messages into
// this channel.
var SSEMEssageBus = make(chan SSEMessage, 100)

// Bus is the SSE implementation of the UI notification contracts declared by
// the consumer packages (chat, messages, ui). Every notification is sent into
// the core dispatcher as an SSEMessage; the SSEMessage model forwards it to the
// shared channel. Log records take a separate, ordered path: see NotifyLog.
type Bus struct {
	dispatch *core.Dispatcher
}

// NewBus returns a Bus that publishes through the given dispatcher. The
// dispatcher must have the SSEMessage model registered (see SSEMessage.Update).
func NewBus(dispatch *core.Dispatcher) *Bus {
	return &Bus{dispatch: dispatch}
}

type SSEMessageType string

const (
	RecvMsg SSEMessageType = "In"
	SendMsg SSEMessageType = "Out"
	ErroMsg SSEMessageType = "Error"
	AlrtMsg SSEMessageType = "Alert"
	TechMsg SSEMessageType = "Tech"
	MeetMsg SSEMessageType = "Meet"
	InfoMsg SSEMessageType = "Info"
	SubsMsg SSEMessageType = "Subs"
	UnsbMsg SSEMessageType = "Unsub"
	SpecMsg SSEMessageType = "Spec"
	// AcknMsg marks a message acknowledgment.
	AcknMsg SSEMessageType = "Ack"

	RosterMsg SSEMessageType = "Roster"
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
	buf.WriteString("\ndata: ")

	// send text (or html) as-is:
	buf.Write(m.Text)

	// marker of end SSE data packet:
	buf.WriteString("\n\n")

	// make copy to prevent mess of data cos we used sync.Pool
	res := make([]byte, buf.Len())
	copy(res, buf.Bytes())
	return res
}

func (b *Bus) NotifyError(text string) {
	b.dispatch.Send(SSEMessage{Type: ErroMsg, Text: htmlpart.MessageError(text)})
}

func (b *Bus) NotifyTech(text string) {
	b.dispatch.Send(SSEMessage{Type: TechMsg, Text: htmlpart.MessageTech(text)})
}

func (b *Bus) NotifyRecv(from string, text any, peer types.GhostID) {
	b.dispatch.Send(SSEMessage{Type: RecvMsg, Text: htmlpart.MessageFrom(text, peer, from)})
}

func (b *Bus) NotifyRecvHTML(from, text string, peer types.GhostID) {
	b.dispatch.Send(SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageFrom(template.HTML(Sanitize(text)), peer, from)}) //nolint:gosec // text is sanitized with bluemonday
}

func (b *Bus) NotifyImage(from, bs64, title string, peer types.GhostID) {
	b.dispatch.Send(SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageImageFrom(bs64, title, peer, from)})
}

func (b *Bus) NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string) {
	// todo: this outgoing image uses RecvMsg instead of SendMsg, so the UI
	// renders the sent image as an incoming message.
	b.dispatch.Send(SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageImageTo(msgID, bs64, title, to, alias)})
}

func (b *Bus) NotifySend(msgID string, text any, to types.GhostID, alias string) {
	b.dispatch.Send(SSEMessage{
		Type: SendMsg, Text: htmlpart.MessageTo(msgID, text, to, alias)})
}

func (b *Bus) NotifyMeet(text string) {
	b.dispatch.Send(SSEMessage{Type: MeetMsg, Text: htmlpart.MessageMeet(text)})
}

func (b *Bus) NotifySubscribe(text string) {
	b.dispatch.Send(SSEMessage{Type: MeetMsg, Text: htmlpart.MessageSubscribe(text)})
}

func (b *Bus) NotifyUnsubscribe(text string) {
	b.dispatch.Send(SSEMessage{Type: MeetMsg, Text: htmlpart.MessageUnsubscribe(text)})
}

func (b *Bus) NotifyContactsUpdate(text []byte) {
	b.dispatch.Send(SSEMessage{Type: RosterMsg, Text: text})
}

func (b *Bus) NotifyAlert(text string) {
	b.dispatch.Send(SSEMessage{Type: AlrtMsg, Text: htmlpart.MessageAlert(text)})
}

func (b *Bus) NotifyInfo(text string) {
	b.dispatch.Send(SSEMessage{Type: InfoMsg, Text: htmlpart.MessageInfo(text)})
}

func (b *Bus) NotifyAck(messageID string) {
	b.dispatch.Send(SSEMessage{Type: AcknMsg, Text: []byte(messageID)})
}

func (b *Bus) NotifySpec(bs64 []byte) {
	b.dispatch.Send(SSEMessage{Type: SpecMsg, Text: bs64})
}

// logFrame renders a log record into the frame the UI log tab shows.
func logFrame(level slog.Level, text string) SSEMessage {
	switch {
	case level >= slog.LevelError:
		return SSEMessage{Type: ErroMsg, Text: htmlpart.MessageError(text)}
	default:
		return SSEMessage{Type: TechMsg, Text: htmlpart.MessageTech(text)}
	}
}

// NotifyLog renders a log record into a Tech or Error frame and enqueues it
// directly into the shared channel, bypassing the dispatcher. Logs are
// diagnostics, not domain events: the dispatcher runs effects in separate
// goroutines, which reorders frames, and a log tab has to keep the order. The
// send is non-blocking, so a slow client drops frames instead of stalling the
// logger.
//
// It is meant to be used as the sink of the logging package.
func NotifyLog(level slog.Level, text string) {
	frame := logFrame(level, text)

	select {
	case SSEMEssageBus <- frame:
	default: // the UI is behind; drop the frame
	}
}
