package handlers

import (
	"bytes"
	"encoding/base64"
	"errors"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
)

const (
	historyLimit        = 25
	historyAround       = historyLimit / 2
	historyUpdatesLimit = 200
)

// MessageStorage reads the stored messages rendered by the chat views.
type MessageStorage interface {
	FeedMessages(before []byte, limit int) ([]messages.Message, error)
	LoadMessages(peer types.GhostID, before []byte, limit int) ([]messages.Message, error)
	AroundMessages(peer types.GhostID, cursor []byte, older, newer int) ([]messages.Message, error)
	SearchMessages(peer types.GhostID, before []byte, limit int, prefilter func([]byte) bool, keep func(messages.Message) bool) ([]messages.Message, error)
	AfterMessages(peer types.GhostID, after []byte, limit int) ([]messages.Message, error)
	HistoryMessage(id []byte) (messages.Message, error)
}

// Aliaser resolves the display name of a peer.
type Aliaser interface {
	Alias(id types.GhostID) string
}

// FileState reports the local state of a file transfer: whether an incoming
// file is stored, and how far an outgoing transfer got.
type FileState interface {
	Ready(fileID string) bool
	Progress(peerKey, fileID string, sha []byte) int64
}

// History renders the latest stored messages as HTML for the chat feed. The at
// query parameter centers the page on a message cursor: the click on a search
// result lands there with both the previous and the following messages around.
func History(store MessageStorage, roster Repo, files FileState, protocols ProtocolDiscovery) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var before []byte
		if value := r.URL.Query().Get("before"); value != "" {
			before = []byte(value)
		}
		at := []byte(r.URL.Query().Get("at"))
		peer := types.GhostID(r.URL.Query().Get("peer"))
		around := len(at) > 0

		var (
			items []messages.Message
			err   error
		)
		switch {
		case around:
			items, err = store.AroundMessages(peer, at, historyAround, historyAround)
		case peer == "":
			items, err = store.FeedMessages(before, historyLimit+1)
		default:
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
		more := len(items) > 0 && (around || len(items) > historyLimit)
		if len(items) > historyLimit {
			items = items[len(items)-historyLimit:]
		}

		var buf bytes.Buffer
		writeMore := func(first messages.Message, day string) {
			params := url.Values{"before": {string(first.Cursor)}}
			if day != "" {
				params.Set("day", day)
			}
			if peer != "" {
				params.Set("peer", string(peer))
			}
			_ = templates.UI.ExecuteTemplate(&buf, "more-button", map[string]string{
				"URL":    "/history?" + params.Encode(),
				"Target": "#history-head",
			})
		}

		var (
			rendered bool
			lastDay  string
		)
		for _, item := range items {
			html, ts := historyRow(item, roster.Alias(item.Peer), files)
			if html == nil {
				continue
			}
			day := htmlpart.DayKey(ts)
			if !rendered {
				rendered = true
				// The More button and the first day rule replace each other as
				// one target: a prepended older page must not leave the
				// previous page's top rule in the middle of a day.
				buf.WriteString(`<div id="history-head">`)
				if more {
					writeMore(item, day)
				}
				buf.Write(htmlpart.DayRule(day))
				buf.WriteString(`</div>`)
			} else if day != lastDay {
				buf.Write(htmlpart.DayRule(day))
			}
			buf.Write(html)
			lastDay = day
		}

		if !rendered && more {
			buf.WriteString(`<div id="history-head">`)
			writeMore(items[0], "")
			buf.WriteString(`</div>`)
		}

		// An older page is prepended above the rows already shown. Its last row
		// is adjacent to the first row of the current page, whose day came in
		// the More URL.
		if len(before) > 0 {
			if day := r.URL.Query().Get("day"); day != "" && (!rendered || lastDay != day) {
				buf.Write(htmlpart.DayRule(day))
			}
		}

		// The bot menu lives in the composer outside #chat-history: opening a
		// direct bot chat asks /bot-menu to fill it in. Paginated and centered
		// pages keep the menu already shown.
		if peer != "" && len(before) == 0 && !around && peerIsBot(peer, roster, protocols) {
			menuURL := "/bot-menu?" + url.Values{"peer": {string(peer)}}.Encode()
			_ = templates.UI.ExecuteTemplate(&buf, "bot-menu-loader", map[string]string{"URL": menuURL})
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	}
}

// HistoryUpdates renders new rows and patches for the visible message IDs.
// New rows are appended by the caller; patched rows carry hx-swap-oob and
// replace their existing elements. This keeps ACK, EDIT, DELETE and REACTION
// changes in sync without reloading the history.
func HistoryUpdates(store MessageStorage, roster Aliaser, files FileState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		peer := types.GhostID(r.URL.Query().Get("peer"))
		after := r.URL.Query().Get("after")

		var items []messages.Message
		if after != "" {
			var err error
			items, err = store.AfterMessages(peer, []byte(after), historyUpdatesLimit)
			if err != nil && !errors.Is(err, messages.ErrNotFound) {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}

		var patches []messages.Message
		seen := make(map[string]bool)
		for id := range strings.SplitSeq(r.URL.Query().Get("ids"), ",") {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			item, err := store.HistoryMessage([]byte(id))
			if err == nil {
				patches = append(patches, item)
				continue
			}
			if !errors.Is(err, messages.ErrNotFound) && !errors.Is(err, messages.ErrDeleted) {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}

		if len(items) == 0 && len(patches) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		var buf bytes.Buffer
		for _, item := range patches {
			row, _ := historyRow(item, roster.Alias(item.Peer), files, true)
			buf.Write(row)
		}

		lastDay := r.URL.Query().Get("day")
		for _, item := range items {
			if seen[string(item.Cursor)] {
				continue // already rendered as a live frame
			}
			html, ts := historyRow(item, roster.Alias(item.Peer), files)
			if html == nil {
				continue
			}
			day := htmlpart.DayKey(ts)
			if day != lastDay {
				buf.Write(htmlpart.DayRule(day))
			}
			buf.Write(html)
			lastDay = day
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	}
}

// historyRow renders one stored message and returns its domain timestamp. The
// payload is unmarshaled once so the caller can group rows by day.
func historyRow(item messages.Message, alias string, files FileState, oob ...bool) ([]byte, time.Time) {
	msg := new(protocol.GhostMessage)
	if err := proto.Unmarshal(item.Data, msg); err != nil {
		return nil, time.Time{}
	}
	return historyMessageFrom(msg, item, alias, files, oob...), time.Unix(msg.GetTimestamp(), 0)
}

func historyMessageFrom(
	msg *protocol.GhostMessage,
	item messages.Message,
	alias string,
	files FileState,
	oob ...bool,
) []byte {
	if msg.GetType() == protocol.GhostMessage_REACTION ||
		msg.GetType() == protocol.GhostMessage_REACTION_DELETE ||
		msg.GetType() == protocol.GhostMessage_DELETE ||
		msg.GetType() == protocol.GhostMessage_EDIT {
		return nil
	}
	if alias == "" {
		alias = string(item.Peer)
	}
	// marked renders the row with hx-swap-oob so htmx replaces the existing
	// element instead of appending it as a new message.
	marked := len(oob) > 0 && oob[0]

	ts := time.Unix(msg.GetTimestamp(), 0)
	if item.Status == messages.Deleted {
		id := msg.GetId()
		if id == "" {
			if i := bytes.LastIndexByte(item.Cursor, ':'); i >= 0 {
				id = string(item.Cursor[i+1:])
			}
		}
		if marked {
			return htmlpart.MessageDeletedOOB(id, item.Peer, alias, ts, item.Direction == messages.Outgoing)
		}
		return htmlpart.MessageDeleted(id, item.Peer, alias, ts, item.Direction == messages.Outgoing)
	}
	reactions := htmlpart.ReactionsHTML(item.Reactions)
	redacted := item.Status == messages.Redacted || item.Status == messages.RedactedDelivered

	switch item.Direction {
	case messages.Incoming:
		switch msg.GetType() {
		case protocol.GhostMessage_TEXT:
			body := htmlpart.RenderText(msg.GetText())
			if redacted || marked {
				return htmlpart.MessageFromEdited(msg.GetId(), body, item.Peer, alias, ts, reactions, redacted, marked)
			}
			return htmlpart.MessageFrom(msg.GetId(), body, item.Peer, alias, ts, reactions)
		case protocol.GhostMessage_HTML:
			text := template.HTML(sse.Sanitize(msg.GetText())) //nolint:gosec // sanitized by sse.Sanitize
			if redacted || marked {
				return htmlpart.MessageHTMLFromEdited(msg.GetId(), text, item.Peer, alias, ts, reactions, redacted, marked)
			}
			return htmlpart.MessageHTMLFrom(msg.GetId(), text, item.Peer, alias, ts, reactions)
		case protocol.GhostMessage_IMAGE:
			bs64 := base64.StdEncoding.EncodeToString(msg.GetBlob())
			if redacted || marked {
				return htmlpart.MessageImageFromEdited(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, reactions, redacted, marked)
			}
			return htmlpart.MessageImageFrom(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, reactions)
		case protocol.GhostMessage_FORWARD:
			inner, err := messages.ForwardInner(msg.GetBlob())
			if err != nil {
				return nil
			}
			note := messages.NormalizeForwardNote(msg.GetText())
			if redacted || marked {
				return htmlpart.MessageForwardFromEdited(msg.GetId(), note, sse.ForwardBody(inner), item.Peer, alias, ts, reactions, redacted, marked)
			}
			return htmlpart.MessageForwardFrom(msg.GetId(), note, sse.ForwardBody(inner), item.Peer, alias, ts, reactions)
		case protocol.GhostMessage_FILE:
			return historyFile(msg, item, alias, ts, reactions, files)
		}
	case messages.Outgoing:
		acked := item.Status == messages.Delivered || item.Status == messages.RedactedDelivered
		failed := item.Status == messages.Failed
		switch msg.GetType() {
		case protocol.GhostMessage_TEXT:
			body := htmlpart.RenderText(msg.GetText())
			if redacted || marked {
				return htmlpart.MessageToEdited(msg.GetId(), body, item.Peer, alias, ts, acked, failed, reactions, redacted, marked)
			}
			return htmlpart.MessageTo(msg.GetId(), body, item.Peer, alias, ts, acked, failed, reactions)
		case protocol.GhostMessage_HTML:
			text := template.HTML(sse.Sanitize(msg.GetText())) //nolint:gosec // sanitized by sse.Sanitize
			if redacted || marked {
				return htmlpart.MessageToEdited(msg.GetId(), text, item.Peer, alias, ts, acked, failed, reactions, redacted, marked)
			}
			return htmlpart.MessageTo(msg.GetId(), text, item.Peer, alias, ts, acked, failed, reactions)
		case protocol.GhostMessage_IMAGE:
			bs64 := base64.StdEncoding.EncodeToString(msg.GetBlob())
			if redacted || marked {
				return htmlpart.MessageImageToEdited(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, acked, failed, reactions, redacted, marked)
			}
			return htmlpart.MessageImageTo(msg.GetId(), bs64, msg.GetText(), item.Peer, alias, ts, acked, failed, reactions)
		case protocol.GhostMessage_FORWARD:
			inner, err := messages.ForwardInner(msg.GetBlob())
			if err != nil {
				return nil
			}
			note := messages.NormalizeForwardNote(msg.GetText())
			if redacted || marked {
				return htmlpart.MessageForwardToEdited(msg.GetId(), note, sse.ForwardBody(inner), item.Peer, alias, ts, acked, failed, reactions, redacted, marked)
			}
			return htmlpart.MessageForwardTo(msg.GetId(), note, sse.ForwardBody(inner), item.Peer, alias, ts, acked, failed, reactions)
		case protocol.GhostMessage_FILE:
			return historyFileTo(msg, item, alias, ts, reactions, files, acked, failed)
		}
	}
	return nil
}

// historyFile renders an incoming FILE row. The descriptor is signed metadata;
// files reports whether the final file is already stored locally.
func historyFile(
	msg *protocol.GhostMessage,
	item messages.Message,
	alias string,
	ts time.Time,
	reactions template.HTML,
	files FileState,
) []byte {
	desc := new(protocol.GhostFileTransfer)
	if err := proto.Unmarshal(msg.GetBlob(), desc); err != nil {
		return nil
	}
	if desc.GetSize() > math.MaxInt64 {
		return nil
	}

	ready := files != nil && files.Ready(msg.GetId())
	percent := htmlpart.PendingPercent
	if ready {
		percent = 100
	}
	return htmlpart.MessageFileFrom(htmlpart.File{
		ID:      msg.GetId(),
		Name:    desc.GetName(),
		Size:    domain.FileSize(int64(desc.GetSize())), //nolint:gosec // checked against MaxInt64 above
		Caption: msg.GetText(),
		Percent: percent,
		Ready:   ready,
		Icon:    htmlpart.FileIcon(desc.GetMime(), desc.GetName()),
		Media:   htmlpart.FileMedia(desc.GetMime()),
	}, item.Peer, alias, ts, reactions)
}

// historyFileTo renders an outgoing FILE row. The cursor gives the last
// acknowledged offset; a missing cursor means the transfer has not started.
func historyFileTo(
	msg *protocol.GhostMessage,
	item messages.Message,
	alias string,
	ts time.Time,
	reactions template.HTML,
	files FileState,
	acked, failed bool,
) []byte {
	desc := new(protocol.GhostFileTransfer)
	if err := proto.Unmarshal(msg.GetBlob(), desc); err != nil {
		return nil
	}
	if desc.GetSize() > math.MaxInt64 {
		return nil
	}
	size := int64(desc.GetSize()) //nolint:gosec // checked against MaxInt64 above

	percent := 0
	if size > 0 && files != nil {
		off := files.Progress(string(item.Peer), msg.GetId(), desc.GetSha256())
		if off > 0 {
			percent = int(float64(off) / float64(size) * 100)
		}
	}
	if percent > 100 {
		percent = 100
	}
	return htmlpart.MessageFileTo(htmlpart.File{
		ID:      msg.GetId(),
		Name:    desc.GetName(),
		Size:    domain.FileSize(size),
		Caption: msg.GetText(),
		Percent: percent,
		Icon:    htmlpart.FileIcon(desc.GetMime(), desc.GetName()),
	}, item.Peer, alias, ts, acked, failed, reactions)
}
