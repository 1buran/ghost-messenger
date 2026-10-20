package handlers

import (
	"bytes"
	"encoding/base64"
	"html"
	"html/template"
	"net/http"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/types"
)

const historyLimit = 50

// HistorySource reads a page of the stored message feed.
type HistorySource interface {
	FeedMessages(before []byte, limit int) ([]messages.Message, error)
}

// AliasSource resolves the display name of a peer.
type AliasSource interface {
	Alias(id types.GhostID) string
}

// History renders the latest stored messages as HTML for the chat feed.
func History(store HistorySource, roster AliasSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := store.FeedMessages(nil, historyLimit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		var buf bytes.Buffer
		for _, item := range items {
			buf.Write(historyMessage(item, roster.Alias(item.Peer)))
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(buf.Bytes())
	}
}

func historyMessage(item messages.Message, alias string) []byte {
	msg := new(protocol.GhostMessage)
	if err := proto.Unmarshal(item.Data, msg); err != nil {
		return nil
	}
	if alias == "" {
		alias = string(item.Peer)
	}

	ts := time.Unix(0, item.Timestamp)
	switch item.Direction {
	case messages.Incoming:
		switch msg.GetType() {
		case protocol.GhostMessage_TEXT:
			text := strings.ReplaceAll(html.EscapeString(msg.GetText()), "\n", "<br>")
			return htmlpart.MessageFrom(template.HTML(text), item.Peer, alias, ts) //nolint:gosec // text is escaped
		case protocol.GhostMessage_HTML:
			text := template.HTML(sse.Sanitize(msg.GetText())) //nolint:gosec // sanitized by sse.Sanitize
			return htmlpart.MessageFrom(text, item.Peer, alias, ts)
		case protocol.GhostMessage_IMAGE:
			bs64 := base64.StdEncoding.EncodeToString(msg.GetBlob())
			return htmlpart.MessageImageFrom(bs64, msg.GetText(), item.Peer, alias, ts)
		}
	case messages.Outgoing:
		switch msg.GetType() {
		case protocol.GhostMessage_TEXT:
			text := strings.ReplaceAll(html.EscapeString(msg.GetText()), "\n", "<br>")
			return htmlpart.MessageTo(msg.GetId(), template.HTML(text), item.Peer, alias, ts, item.Status == messages.Delivered) //nolint:gosec // text is escaped
		case protocol.GhostMessage_HTML:
			text := template.HTML(sse.Sanitize(msg.GetText())) //nolint:gosec // sanitized by sse.Sanitize
			return htmlpart.MessageTo(msg.GetId(), text, item.Peer, alias, ts, item.Status == messages.Delivered)
		case protocol.GhostMessage_IMAGE:
			bs64 := base64.StdEncoding.EncodeToString(msg.GetBlob())
			return htmlpart.MessageImageTo(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, item.Status == messages.Delivered)
		}
	}
	return nil
}
