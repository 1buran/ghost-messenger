package sse

import (
	"bytes"
	"html/template"
	"sync"

	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/types"
)

// SSEMEssageBus is the shared event channel. // todo: replace the shared
// channel with per-client subscriptions in the Bus so multiple /events
// clients don't steal messages from each other, and make sends non-blocking
// (currently a full buffer freezes stream handlers and HTTP handlers).
var SSEMEssageBus = make(chan SSEMessage, 100)

// Bus is the SSE implementation of the UI notification contracts declared by
// consumer packages (chat.Notifier, node.Notifier, ui.Notifier, ...). It
// currently forwards every event into the shared SSEMEssageBus channel.
type Bus struct {
	ch chan SSEMessage
}

// NewBus returns a Bus that publishes to the shared SSE channel.
func NewBus() *Bus {
	return &Bus{ch: SSEMEssageBus}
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
	b.ch <- SSEMessage{Type: ErroMsg, Text: htmlpart.MessageError(text)}
}

func (b *Bus) NotifyTech(text string) {
	b.ch <- SSEMessage{Type: TechMsg, Text: htmlpart.MessageTech(text)}
}

func (b *Bus) NotifyRecv(from string, text any, peer types.GhostID) {
	b.ch <- SSEMessage{Type: RecvMsg, Text: htmlpart.MessageFrom(text, peer, from)}
}

func (b *Bus) NotifyRecvHTML(from, text string, peer types.GhostID) {
	b.ch <- SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageFrom(template.HTML(Sanitize(text)), peer, from)} //nolint:gosec // text is sanitized with bluemonday
}

func (b *Bus) NotifyImage(from, bs64, title string, peer types.GhostID) {
	b.ch <- SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageImageFrom(bs64, title, peer, from)}
}

func (b *Bus) NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string) {
	// todo: this outgoing image uses RecvMsg instead of SendMsg, so the UI
	// renders the sent image as an incoming message.
	b.ch <- SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageImageTo(msgID, bs64, title, to, alias)}
}

func (b *Bus) NotifySend(msgID string, text any, to types.GhostID, alias string) {
	b.ch <- SSEMessage{
		Type: SendMsg, Text: htmlpart.MessageTo(msgID, text, to, alias)}
}

func (b *Bus) NotifyMeet(text string) {
	b.ch <- SSEMessage{Type: MeetMsg, Text: htmlpart.MessageMeet(text)}
}

func (b *Bus) NotifySubscribe(text string) {
	b.ch <- SSEMessage{Type: MeetMsg, Text: htmlpart.MessageSubscribe(text)}
}

func (b *Bus) NotifyUnsubscribe(text string) {
	b.ch <- SSEMessage{Type: MeetMsg, Text: htmlpart.MessageUnsubscribe(text)}
}

func (b *Bus) NotifyContactsUpdate(text []byte) {
	b.ch <- SSEMessage{Type: RosterMsg, Text: text}
}

func (b *Bus) NotifyAlert(text string) {
	b.ch <- SSEMessage{Type: AlrtMsg, Text: htmlpart.MessageAlert(text)}
}

func (b *Bus) NotifyInfo(text string) {
	b.ch <- SSEMessage{Type: InfoMsg, Text: htmlpart.MessageInfo(text)}
}

func (b *Bus) NotifyAck(messageID string) {
	b.ch <- SSEMessage{Type: AcknMsg, Text: []byte(messageID)}
}

func (b *Bus) NotifySpec(bs64 []byte) {
	b.ch <- SSEMessage{Type: SpecMsg, Text: bs64}
}
