package sse

import (
	"bytes"
	"html/template"
	"sync"

	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/types"
)

var (
	SSEMEssageBus = make(chan SSEMessage, 100) // todo: blocking send into a shared channel is dangerous: once the buffer
	// fills (no /events consumer, WebView closed) every NotifyAbout* blocks and
	// freezes stream handlers and HTTP handlers. Use a non-blocking send with a
	// drop policy, or a per-client subscription/broadcast model.
)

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

func NotifyAboutError(text string) {
	SSEMEssageBus <- SSEMessage{Type: ErroMsg, Text: htmlpart.MessageError(text)}
}

func NotifyAboutTech(text string) {
	SSEMEssageBus <- SSEMessage{Type: TechMsg, Text: htmlpart.MessageTech(text)}
}

func NotifyAboutRecv(from string, text any, peer types.GhostID) {
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: htmlpart.MessageFrom(text, peer, from)}
}

func NotifyAboutRecvHTML(from, text string, peer types.GhostID) {
	SSEMEssageBus <- SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageFrom(template.HTML(Sanitize(text)), peer, from)} //nolint:gosec // text is sanitized with bluemonday
}

func NotifyAboutImage(from, bs64, title string, peer types.GhostID) {
	SSEMEssageBus <- SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageImageFrom(bs64, title, peer, from)}
}

func NotifyAboutSendImage(msgID, bs64, title string, to types.GhostID, alias string) {
	// todo: this outgoing image uses RecvMsg instead of SendMsg, so the UI
	// renders the sent image as an incoming message.
	SSEMEssageBus <- SSEMessage{
		Type: RecvMsg, Text: htmlpart.MessageImageTo(msgID, bs64, title, to, alias)}
}

func NotifyAboutSend(msgID string, text any, to types.GhostID, alias string) {
	SSEMEssageBus <- SSEMessage{
		Type: SendMsg, Text: htmlpart.MessageTo(msgID, text, to, alias)}
}

func NotifyAboutMeet(text string) {
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: htmlpart.MessageMeet(text)}
}

func NotifyAboutSubscribe(text string) {
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: htmlpart.MessageSubscribe(text)}
}

func NotifyAboutUnsubscribe(text string) {
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: htmlpart.MessageUnsubscribe(text)}
}

func NotifyAboutContactsUpdate(text []byte) {
	SSEMEssageBus <- SSEMessage{Type: RosterMsg, Text: text}
}

func NotifyAboutAlert(text string) {
	SSEMEssageBus <- SSEMessage{Type: AlrtMsg, Text: htmlpart.MessageAlert(text)}
}

func NotifyAboutInfo(text string) {
	SSEMEssageBus <- SSEMessage{Type: InfoMsg, Text: htmlpart.MessageInfo(text)}
}

func NotifyAboutAck(messageID string) {
	SSEMEssageBus <- SSEMessage{Type: AcknMsg, Text: []byte(messageID)}
}

func NotifyAboutSpec(bs64 []byte) {
	SSEMEssageBus <- SSEMessage{Type: SpecMsg, Text: bs64}
}
