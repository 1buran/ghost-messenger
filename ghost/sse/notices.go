package sse

import (
	"github.com/1buran/ghost-messenger/ghost/core"
	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/node"
)

// NoticeModel renders node NoticeTech and NoticeError events into SSEMessage
// frames. The dispatcher delivers those frames to the SSEMessage model,
// which forwards them to the shared SSE channel.
type NoticeModel struct{}

// NewNoticeModel returns a NoticeModel.
func NewNoticeModel() *NoticeModel {
	return &NoticeModel{}
}

// Update implements core.Model.
func (m *NoticeModel) Update(msg core.Msg) core.Effect {
	switch msg := msg.(type) {
	case node.NoticeTech:
		return func() core.Msg {
			return SSEMessage{Type: TechMsg, Text: htmlpart.MessageTech(msg.Text)}
		}
	case node.NoticeError:
		return func() core.Msg {
			return SSEMessage{Type: ErroMsg, Text: htmlpart.MessageError(msg.Text)}
		}
	}
	return nil
}
