package handlers

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/types"
)

const historyLimit = 25

// HistorySource reads a page of stored messages, globally or for one peer.
type HistorySource interface {
	FeedMessages(before []byte, limit int) ([]messages.Message, error)
	LoadMessages(peer types.GhostID, before []byte, limit int) ([]messages.Message, error)
}

// AliasSource resolves the display name of a peer.
type AliasSource interface {
	Alias(id types.GhostID) string
}

// History renders the latest stored messages as HTML for the chat feed.
func History(store HistorySource, roster AliasSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var before []byte
		if value := r.URL.Query().Get("before"); value != "" {
			before = []byte(value)
		}
		peer := types.GhostID(r.URL.Query().Get("peer"))

		var (
			items []messages.Message
			err   error
		)
		if peer == "" {
			items, err = store.FeedMessages(before, historyLimit+1)
		} else {
			items, err = store.LoadMessages(peer, before, historyLimit+1)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		// todo: count only the rows historyMessage actually renders. The limit
		// is applied to stored records before EDIT/DELETE/REACTION controls are
		// dropped, so a page can show fewer messages and the visible history
		// starts later than on the peer. Load more pages until historyLimit
		// visible rows are collected and keep the cursor on the oldest rendered
		// row.
		more := len(items) > historyLimit
		if more {
			items = items[len(items)-historyLimit:]
		}

		var buf bytes.Buffer
		if more {
			params := url.Values{"before": {string(items[0].Cursor)}}
			if peer != "" {
				params.Set("peer", string(peer))
			}
			moreURL := "/history?" + params.Encode()
			_, _ = fmt.Fprintf(&buf, `<button type="button" class="history-more flex w-full items-center justify-center gap-2 py-2 text-[0.55rem] uppercase text-ghost-neon opacity-70 transition-opacity hover:opacity-100 cursor-pointer" hx-get="%s" hx-target="this" hx-swap="outerHTML show:none" hx-disabled-elt="this"><i data-lucide="chevron-up" class="h-3 w-3"></i><span class="tracking-[0.3em] -mr-[0.3em]">more</span><i data-lucide="chevron-up" class="h-3 w-3"></i></button>`, html.EscapeString(moreURL))
		}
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
	if msg.GetType() == protocol.GhostMessage_REACTION ||
		msg.GetType() == protocol.GhostMessage_REACTION_DELETE ||
		msg.GetType() == protocol.GhostMessage_DELETE ||
		msg.GetType() == protocol.GhostMessage_EDIT {
		return nil
	}
	if alias == "" {
		alias = string(item.Peer)
	}

	ts := time.Unix(0, item.Timestamp)
	if item.Status == messages.Deleted {
		return htmlpart.MessageDeleted(msg.GetId(), item.Peer, alias, ts, item.Direction == messages.Outgoing)
	}
	reactions := htmlpart.ReactionsHTML(item.Reactions)
	redacted := item.Status == messages.Redacted || item.Status == messages.RedactedDelivered

	switch item.Direction {
	case messages.Incoming:
		switch msg.GetType() {
		case protocol.GhostMessage_TEXT:
			text := strings.ReplaceAll(html.EscapeString(msg.GetText()), "\n", "<br>")
			if redacted {
				return htmlpart.MessageFromEdited(msg.GetId(), template.HTML(text), item.Peer, alias, ts, reactions, true, false) //nolint:gosec // text is escaped
			}
			return htmlpart.MessageFrom(msg.GetId(), template.HTML(text), item.Peer, alias, ts, reactions) //nolint:gosec // text is escaped
		case protocol.GhostMessage_HTML:
			text := template.HTML(sse.Sanitize(msg.GetText())) //nolint:gosec // sanitized by sse.Sanitize
			if redacted {
				return htmlpart.MessageFromEdited(msg.GetId(), text, item.Peer, alias, ts, reactions, true, false)
			}
			return htmlpart.MessageFrom(msg.GetId(), text, item.Peer, alias, ts, reactions)
		case protocol.GhostMessage_IMAGE:
			bs64 := base64.StdEncoding.EncodeToString(msg.GetBlob())
			if redacted {
				return htmlpart.MessageImageFromEdited(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, reactions, true, false)
			}
			return htmlpart.MessageImageFrom(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, reactions)
		case protocol.GhostMessage_FORWARD:
			inner, err := messages.ForwardInner(msg.GetBlob())
			if err != nil {
				return nil
			}
			note := messages.NormalizeForwardNote(msg.GetText())
			if redacted {
				return htmlpart.MessageForwardFromEdited(msg.GetId(), note, sse.ForwardBody(inner), item.Peer, alias, ts, reactions, true, false)
			}
			return htmlpart.MessageForwardFrom(msg.GetId(), note, sse.ForwardBody(inner), item.Peer, alias, ts, reactions)
		}
	case messages.Outgoing:
		acked := item.Status == messages.Delivered || item.Status == messages.RedactedDelivered
		failed := item.Status == messages.Failed
		switch msg.GetType() {
		case protocol.GhostMessage_TEXT:
			text := strings.ReplaceAll(html.EscapeString(msg.GetText()), "\n", "<br>")
			if redacted {
				return htmlpart.MessageToEdited(msg.GetId(), template.HTML(text), item.Peer, alias, ts, acked, failed, reactions, true, false) //nolint:gosec // text is escaped
			}
			return htmlpart.MessageTo(msg.GetId(), template.HTML(text), item.Peer, alias, ts, acked, failed, reactions) //nolint:gosec // text is escaped
		case protocol.GhostMessage_HTML:
			text := template.HTML(sse.Sanitize(msg.GetText())) //nolint:gosec // sanitized by sse.Sanitize
			if redacted {
				return htmlpart.MessageToEdited(msg.GetId(), text, item.Peer, alias, ts, acked, failed, reactions, true, false)
			}
			return htmlpart.MessageTo(msg.GetId(), text, item.Peer, alias, ts, acked, failed, reactions)
		case protocol.GhostMessage_IMAGE:
			bs64 := base64.StdEncoding.EncodeToString(msg.GetBlob())
			if redacted {
				return htmlpart.MessageImageToEdited(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, acked, failed, reactions, true, false)
			}
			return htmlpart.MessageImageTo(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, acked, failed, reactions)
		case protocol.GhostMessage_FORWARD:
			inner, err := messages.ForwardInner(msg.GetBlob())
			if err != nil {
				return nil
			}
			note := messages.NormalizeForwardNote(msg.GetText())
			if redacted {
				return htmlpart.MessageForwardToEdited(msg.GetId(), note, sse.ForwardBody(inner), item.Peer, alias, ts, acked, failed, reactions, true, false)
			}
			return htmlpart.MessageForwardTo(msg.GetId(), note, sse.ForwardBody(inner), item.Peer, alias, ts, acked, failed, reactions)
		}
	}
	return nil
}
