package sse

import (
	"bytes"
	"html/template"
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/ghost/htmlpart"
)

var (
	SSEMEssageBus = make(chan SSEMessage, 100)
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
	AcknMsg SSEMessageType = "Ack" // Acknowledge, message sending confirmation indicator

	RosterMsg SSEMessageType = "Roster"
)

type SSEMessage struct {
	Type SSEMessageType
	Text []byte
	Time time.Time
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
	ts := time.Now()
	txt := htmlpart.MessageError(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: ErroMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutTech(text string) {
	ts := time.Now()
	txt := htmlpart.MessageTech(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: TechMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutRecv(from string, text any, peer string) {
	ts := time.Now()
	txt := htmlpart.MessageFrom(ts.Format(time.TimeOnly), from, peer, text)
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutRecvHTML(from, text string, peer string) {
	ts := time.Now()
	text = Sanitize(text)
	txt := htmlpart.MessageFrom(ts.Format(time.TimeOnly), from, peer, template.HTML(text))
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutImage(from, bs64, title string, peer string) {
	ts := time.Now()
	txt := htmlpart.MessageImageFrom(ts.Format(time.TimeOnly), from, peer, bs64, title)
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutSendImage(msgID, to, bs64, title string, peer string) {
	ts := time.Now()
	txt := htmlpart.MessageImageTo(msgID, ts.Format(time.TimeOnly), to, peer, bs64, title)
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutSend(msgID, to string, text any, peer string) {
	ts := time.Now()
	txt := htmlpart.MessageTo(msgID, ts.Format(time.TimeOnly), to, peer, text)
	SSEMEssageBus <- SSEMessage{Type: SendMsg, Text: txt, Time: ts}
}

func NotifyAboutMeet(text string) {
	ts := time.Now()
	txt := htmlpart.MessageMeet(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutSubscribe(text string) {
	ts := time.Now()
	txt := htmlpart.MessageSubscribe(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutUnsubscribe(text string) {
	ts := time.Now()
	txt := htmlpart.MessageUnsubscribe(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutContactsUpdate(text []byte) {
	SSEMEssageBus <- SSEMessage{Type: RosterMsg, Text: text, Time: time.Now()}
}

func NotifyAboutAlert(text string) {
	ts := time.Now()
	txt := htmlpart.MessageAlert(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: AlrtMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutInfo(text string) {
	ts := time.Now()
	txt := htmlpart.MessageInfo(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: InfoMsg, Text: txt, Time: time.Now()}
}

func NotifyAboutAck(messageID string) {
	SSEMEssageBus <- SSEMessage{Type: AcknMsg, Text: []byte(messageID), Time: time.Now()}
}

func NotifyAboutSpec(bs64 []byte) {
	SSEMEssageBus <- SSEMessage{Type: SpecMsg, Text: bs64, Time: time.Now()}
}
