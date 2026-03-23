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
	UserMsg SSEMessageType = "User"
	AcknMsg SSEMessageType = "Ack" // Acknowledge, message sending confirmation indicator

	ContactsUpdateMsg SSEMessageType = "CntUpd"
)

type SSEMessage struct {
	Type SSEMessageType
	Text string
	Time time.Time
}

func (m SSEMessage) String() (msg string) {
	switch m.Type {
	case ContactsUpdateMsg, SendMsg, RecvMsg, AcknMsg:
		msg = fmt.Sprintf("event: %s\ndata: %s\n\n", m.Type, m.Text)
	default:
		msg = fmt.Sprintf(
			"event: %s\ndata: <div class='msg-%s'><span class='msg-ts mr-2'>%s</span>%s</div>\n\n",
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

func NotifyAboutSend(msgID, from, text string) {
	ts := time.Now()
	text = htmlpart.MessageTo(msgID, ts.Format(time.TimeOnly), from, text)
	SSEMEssageBus <- SSEMessage{Type: SendMsg, Text: text, Time: ts}
}

func NotifyAboutMeet(text string) {
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: text, Time: time.Now()}
}

func NotifyAboutContactsUpdate(text string) {
	SSEMEssageBus <- SSEMessage{Type: ContactsUpdateMsg, Text: text, Time: time.Now()}
}

func NotifyAboutAlert(text string) {
	SSEMEssageBus <- SSEMessage{Type: AlrtMsg, Text: text, Time: time.Now()}
}

func NotifyUser(text string) {
	SSEMEssageBus <- SSEMessage{Type: UserMsg, Text: text, Time: time.Now()}
}

func NotifyAboutAck(messageID string) {
	SSEMEssageBus <- SSEMessage{Type: AcknMsg, Text: messageID, Time: time.Now()}
}
