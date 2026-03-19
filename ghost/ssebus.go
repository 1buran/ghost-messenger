package ghost

import (
	"fmt"
	"strings"
	"time"
)

var (
	SSEMEssageBus = make(chan SSEMessage, 100)
)

type SSEMessageType string

const (
	RecvMsg SSEMessageType = "In"
	SendMsg SSEMessageType = "Out"
	ErroMsg SSEMessageType = "Error"
	TechMsg SSEMessageType = "Tech"
	MeetMsg SSEMessageType = "Meet"

	ContactsUpdateMsg SSEMessageType = "CntUpd"
)

type SSEMessage struct {
	Type SSEMessageType
	Text string
	Time time.Time
}

func (m SSEMessage) String() (msg string) {
	switch m.Type {
	case ContactsUpdateMsg:
		msg = fmt.Sprintf("event: %s\ndata: <div class='contacts'>%s</div>\n\n", m.Type, m.Text)
	default:
		msg = fmt.Sprintf(
			"event: %s\ndata: <div class='msg-%s'><span class='msg-ts'>%s</span> %s</div>\n\n",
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

func NotifyAboutRecv(text string) {
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: text, Time: time.Now()}
}

func NotifyAboutSend(text string) {
	SSEMEssageBus <- SSEMessage{Type: SendMsg, Text: text, Time: time.Now()}
}

func NotifyAboutMeet(text string) {
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: text, Time: time.Now()}
}

func NotifyAboutContactsUpdate(text string) {
	SSEMEssageBus <- SSEMessage{Type: ContactsUpdateMsg, Text: text, Time: time.Now()}
}
