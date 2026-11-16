package sse

import (
	"encoding/base64"
	"html"
	"html/template"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
)

// NotifyEdited replaces the rendered message row with its edited payload. The
// row uses an out-of-band swap; a redacted status also adds the marker to the
// right-side meta, after the reactions and next to the delivery flag. An edit
// that never left the queue keeps its queued status and is rendered without the
// marker.
func (b *Bus) NotifyEdited(msg messages.Message, alias string) {
	payload := new(protocol.GhostMessage)
	if err := proto.Unmarshal(msg.Data, payload); err != nil {
		return
	}
	if alias == "" {
		alias = string(msg.Peer)
	}
	row := editedRow(payload, msg, alias)
	if len(row) == 0 {
		return
	}
	b.dispatcher.Dispatch(SSEMessage{Type: EditMsg, Text: row})
}

// editedRow renders the replacement row of one stored message.
func editedRow(payload *protocol.GhostMessage, msg messages.Message, alias string) []byte {
	ts := time.Unix(0, msg.Timestamp)
	outgoing := msg.Direction == messages.Outgoing
	redacted := msg.Status == messages.Redacted || msg.Status == messages.RedactedDelivered
	acked := outgoing && (msg.Status == messages.Delivered || msg.Status == messages.RedactedDelivered)
	reactions := htmlpart.ReactionsHTML(msg.Reactions)

	switch payload.GetType() {
	case protocol.GhostMessage_TEXT:
		text := strings.ReplaceAll(html.EscapeString(payload.GetText()), "\n", "<br>")
		if outgoing {
			return htmlpart.MessageToEdited(payload.GetId(), template.HTML(text), msg.Peer, alias, ts, acked, false, reactions, redacted, true) //nolint:gosec // text is escaped
		}
		return htmlpart.MessageFromEdited(payload.GetId(), template.HTML(text), msg.Peer, alias, ts, reactions, redacted, true) //nolint:gosec // text is escaped
	case protocol.GhostMessage_HTML:
		text := template.HTML(Sanitize(payload.GetText())) //nolint:gosec // text is sanitized with bluemonday
		if outgoing {
			return htmlpart.MessageToEdited(payload.GetId(), text, msg.Peer, alias, ts, acked, false, reactions, redacted, true)
		}
		return htmlpart.MessageFromEdited(payload.GetId(), text, msg.Peer, alias, ts, reactions, redacted, true)
	case protocol.GhostMessage_IMAGE:
		bs64 := base64.StdEncoding.EncodeToString(payload.GetBlob())
		if outgoing {
			return htmlpart.MessageImageToEdited(payload.GetId(), bs64, payload.GetText(), msg.Peer, alias, ts, acked, false, reactions, redacted, true)
		}
		return htmlpart.MessageImageFromEdited(payload.GetId(), bs64, payload.GetText(), msg.Peer, alias, ts, reactions, redacted, true)
	case protocol.GhostMessage_FORWARD:
		inner, err := messages.ForwardInner(payload.GetBlob())
		if err != nil {
			return nil
		}
		note := messages.NormalizeForwardNote(payload.GetText())
		body := ForwardBody(inner)
		if outgoing {
			return htmlpart.MessageForwardToEdited(payload.GetId(), note, body, msg.Peer, alias, ts, acked, false, reactions, redacted, true)
		}
		return htmlpart.MessageForwardFromEdited(payload.GetId(), note, body, msg.Peer, alias, ts, reactions, redacted, true)
	default:
		return nil
	}
}
