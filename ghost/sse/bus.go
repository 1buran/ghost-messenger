package sse

import (
	"fmt"
	"strings"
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
	AcknMsg SSEMessageType = "Ack" // Acknowledge, message sending confirmation indicator

	RosterMsg SSEMessageType = "Roster"
)

type SSEMessage struct {
	Type SSEMessageType
	Text string
	Time time.Time
}

func (m SSEMessage) String() (msg string) {
	switch m.Type {
	case RosterMsg, SendMsg, RecvMsg, AcknMsg, AlrtMsg, InfoMsg, MeetMsg:
		msg = fmt.Sprintf("event: %s\ndata: %s\n\n", m.Type, m.Text)
	default:
		msg = fmt.Sprintf(
			"event: %s\ndata: <div class='msg-%s px-2'><span class='msg-ts mr-2'>%s</span>%s</div>\n\n",
			m.Type, strings.ToLower(string(m.Type)), m.Time.Format(time.TimeOnly), m.Text)
	}
	return
}

func NotifyAboutError(text string) {
	SSEMEssageBus <- SSEMessage{Type: ErroMsg, Text: text, Time: time.Now()}
}

func NotifyAboutTech(text string) {
	SSEMEssageBus <- SSEMessage{Type: TechMsg, Text: text, Time: time.Now()}
}

func NotifyAboutRecv(from, text string) {
	ts := time.Now()
	text = htmlpart.MessageFrom(ts.Format(time.TimeOnly), from, text)
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: text, Time: time.Now()}
}

func NotifyAboutImage(from, bs64, title string) {
	ts := time.Now()
	text := htmlpart.MessageImageFrom(ts.Format(time.TimeOnly), from, bs64, title)
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: text, Time: time.Now()}
}

func NotifyAboutSendImage(msgID, from, bs64, title string) {
	ts := time.Now()
	text := htmlpart.MessageImageTo(msgID, ts.Format(time.TimeOnly), from, bs64, title)
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: text, Time: time.Now()}
}

func NotifyAboutSend(msgID, from, text string) {
	ts := time.Now()
	text = htmlpart.MessageTo(msgID, ts.Format(time.TimeOnly), from, text)
	SSEMEssageBus <- SSEMessage{Type: SendMsg, Text: text, Time: ts}
}

func NotifyAboutMeet(text string) {
	ts := time.Now()
	text = htmlpart.MessageMeet(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: text, Time: time.Now()}
}

func NotifyAboutSubscribe(text string) {
	ts := time.Now()
	text = htmlpart.MessageSubscribe(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: text, Time: time.Now()}
}

func NotifyAboutUnsubscribe(text string) {
	ts := time.Now()
	text = htmlpart.MessageUnsubscribe(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: text, Time: time.Now()}
}

func NotifyAboutContactsUpdate(text string) {
	SSEMEssageBus <- SSEMessage{Type: RosterMsg, Text: text, Time: time.Now()}
}

func NotifyAboutAlert(text string) {
	ts := time.Now()
	text = htmlpart.MessageAlert(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: AlrtMsg, Text: text, Time: time.Now()}
}

func NotifyAboutInfo(text string) {
	ts := time.Now()
	text = htmlpart.MessageInfo(ts.Format(time.TimeOnly), text)
	SSEMEssageBus <- SSEMessage{Type: InfoMsg, Text: text, Time: time.Now()}
}

func NotifyAboutAck(messageID string) {
	SSEMEssageBus <- SSEMessage{Type: AcknMsg, Text: messageID, Time: time.Now()}
}
