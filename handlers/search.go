package handlers

import (
	"bytes"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
)

// Search renders the stored messages containing a literal pattern. The output
// mirrors the history: the oldest match of the page comes first, and the More
// button above it loads the next older matches.
func Search(store MessageStorage, roster Aliaser, files FileState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if query == "" {
			http.Error(w, "search query is empty", http.StatusBadRequest)
			return
		}

		var before []byte
		if value := r.URL.Query().Get("before"); value != "" {
			before = []byte(value)
		}
		peer := types.GhostID(r.URL.Query().Get("peer"))
		pattern := strings.ToLower(query)
		folded := []rune(pattern)

		items, err := store.SearchMessages(peer, before, historyLimit+1,
			func(data []byte) bool { return containsFold(data, folded) },
			func(item messages.Message) bool { return messageHasText(item, pattern) },
		)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		more := len(items) > historyLimit
		if more {
			items = items[len(items)-historyLimit:]
		}

		var buf bytes.Buffer
		if more {
			params := url.Values{"q": {query}, "before": {string(items[0].Cursor)}}
			if peer != "" {
				params.Set("peer", string(peer))
			}
			moreURL := "/search?" + params.Encode()
			_ = templates.UI.ExecuteTemplate(&buf, "more-button", map[string]string{
				"URL":         moreURL,
				"Sync":        "#chat-history:replace",
				"ErrorTarget": "#chat-history",
			})
		}
		for _, item := range items {
			row := historyMessage(item, roster.Alias(item.Peer), files)
			if row == nil {
				continue
			}
			_, _ = fmt.Fprintf(&buf, `<div class="search-hit" data-search-cursor="%s">`, html.EscapeString(string(item.Cursor)))
			buf.Write(row)
			buf.WriteString("</div>")
		}
		if buf.Len() == 0 {
			buf.WriteString(`<div class="py-4 text-center text-[0.55rem] uppercase tracking-[0.3em] opacity-40">No matches</div>`)
		}

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(buf.Bytes())
	}
}

// messageHasText reports whether a renderable stored message contains the
// lowercased pattern in its visible text. Control messages never match.
func messageHasText(item messages.Message, pattern string) bool {
	msg := new(protocol.GhostMessage)
	if err := proto.Unmarshal(item.Data, msg); err != nil {
		return false
	}

	switch msg.GetType() {
	case protocol.GhostMessage_TEXT, protocol.GhostMessage_HTML, protocol.GhostMessage_IMAGE:
		return strings.Contains(strings.ToLower(msg.GetText()), pattern)
	case protocol.GhostMessage_FORWARD:
		if strings.Contains(strings.ToLower(msg.GetText()), pattern) {
			return true
		}
		inner, err := messages.ForwardInner(msg.GetBlob())
		return err == nil && strings.Contains(strings.ToLower(inner.GetText()), pattern)
	case protocol.GhostMessage_FILE:
		if strings.Contains(strings.ToLower(msg.GetText()), pattern) {
			return true
		}
		desc := new(protocol.GhostFileTransfer)
		return proto.Unmarshal(msg.GetBlob(), desc) == nil &&
			strings.Contains(strings.ToLower(desc.GetName()), pattern)
	default:
		return false
	}
}

// containsFold reports whether data contains the lowercased pattern runes,
// ignoring Unicode case. The stored body is a marshaled GhostMessage, so its
// string fields are plain UTF-8 bytes; the storage scan uses this to reject
// records before reading their metadata. A hit can still come from metadata or
// an image blob and is confirmed on the decoded message.
func containsFold(data []byte, pattern []rune) bool {
	if len(pattern) == 0 {
		return true
	}

	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if unicode.ToLower(r) == pattern[0] && matchFold(data[i+size:], pattern[1:]) {
			return true
		}
		i += size
	}
	return false
}

// matchFold reports whether data starts with the lowercased pattern runes,
// ignoring Unicode case.
func matchFold(data []byte, pattern []rune) bool {
	for _, want := range pattern {
		if len(data) == 0 {
			return false
		}
		r, size := utf8.DecodeRune(data)
		if unicode.ToLower(r) != want {
			return false
		}
		data = data[size:]
	}
	return true
}
