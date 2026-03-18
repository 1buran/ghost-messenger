package ghost

import (
	"fmt"
	"strings"
)

var (
	SSEMEssageBus = make(chan SSEMessage, 10)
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
}

func (m SSEMessage) String() string {
	return fmt.Sprintf("event: %s\ndata: <div class='msg-%s'>%s</div>\n\n",
		m.Type, strings.ToLower(string(m.Type)), m.Text)
}

func NotifyAboutError(text string) {
	SSEMEssageBus <- SSEMessage{Type: ErroMsg, Text: text}
}

func NotifyAboutTech(text string) {
	SSEMEssageBus <- SSEMessage{Type: TechMsg, Text: text}
}

func NotifyAboutRecv(text string) {
	SSEMEssageBus <- SSEMessage{Type: RecvMsg, Text: text}
}

func NotifyAboutSend(text string) {
	SSEMEssageBus <- SSEMessage{Type: SendMsg, Text: text}
}

func NotifyAboutMeet(text string) {
	SSEMEssageBus <- SSEMessage{Type: MeetMsg, Text: text}
}
