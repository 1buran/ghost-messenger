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
)

type SSEMessage struct {
	Type SSEMessageType
	Text string
	Time time.Time
}

func (m SSEMessage) String() string {
	return fmt.Sprintf(
		"event: %s\ndata: <div class='msg-%s'><span class='msg-ts'>%s</span> %s</div>\n\n",
		m.Type, strings.ToLower(string(m.Type)), m.Time.Format(time.TimeOnly), m.Text)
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
