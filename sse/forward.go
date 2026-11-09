package sse

import (
	"encoding/base64"
	"html"
	"html/template"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// ForwardBody renders the content-only inner message of a forward. It is used
// by both live frames and the stored history, so the sanitizing rules stay in
// one place: TEXT is escaped, HTML goes through the regular message sanitizer,
// and IMAGE reuses the image block of a normal message.
func ForwardBody(inner *protocol.GhostMessage) template.HTML {
	switch inner.GetType() {
	case protocol.GhostMessage_TEXT:
		text := strings.ReplaceAll(html.EscapeString(inner.GetText()), "\n", "<br>")
		return template.HTML(text) //nolint:gosec // text is escaped with html.EscapeString
	case protocol.GhostMessage_HTML:
		return template.HTML(Sanitize(inner.GetText())) //nolint:gosec // text is sanitized with bluemonday
	case protocol.GhostMessage_IMAGE:
		bs64 := base64.StdEncoding.EncodeToString(inner.GetBlob())
		return template.HTML(htmlpart.MessageImageBody(bs64, inner.GetText())) //nolint:gosec // the template escapes the caption
	default:
		return ""
	}
}

// NotifyForwardFrom publishes an incoming forwarded message.
func (b *Bus) NotifyForwardFrom(msgID, from, note string, inner *protocol.GhostMessage, peer types.GhostID) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: RecvMsg,
		Text: htmlpart.MessageForwardFrom(msgID, note, ForwardBody(inner), peer, from, time.Now(), ""),
	})
}

// NotifySendForward publishes an outgoing forwarded message.
func (b *Bus) NotifySendForward(msgID, note string, inner *protocol.GhostMessage, to types.GhostID, alias string) {
	b.dispatcher.Dispatch(SSEMessage{
		Type: SendMsg,
		Text: htmlpart.MessageForwardTo(msgID, note, ForwardBody(inner), to, alias, time.Now(), false, false, ""),
	})
}
