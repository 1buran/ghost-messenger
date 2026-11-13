package htmlpart

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/types"
)

//go:embed parts/*.html
var partsFS embed.FS

var Parts *template.Template

func init() {
	Parts = template.Must(LoadParts())
}

var (
	removeSpaceDuplicates        = regexp.MustCompile(`\s{2,}`)
	removeExtraSpacesBetweenTags = regexp.MustCompile(`>\s*<`)
)

func ForceOneLine(b []byte) []byte {
	return removeExtraSpacesBetweenTags.ReplaceAll(
		removeSpaceDuplicates.ReplaceAll(
			bytes.ReplaceAll(b, []byte("\n"), []byte("")), []byte(" ")), []byte("><"))
}

func LoadParts() (parts *template.Template, err error) {
	parts = template.New("")

	err = fs.WalkDir(partsFS, "parts", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}

		b, err := partsFS.ReadFile(path)
		if err != nil {
			return err
		}

		oneline := ForceOneLine(b)

		name := filepath.Base(path)
		_, err = parts.New(name).Parse(string(oneline))
		return err
	})

	return
}

var buffers = sync.Pool{
	New: func() any {
		b := new(bytes.Buffer)
		b.Grow(1024)
		return b
	},
}

func renderTemplate(name string, data any) []byte {
	if data, ok := data.(map[string]any); ok {
		if _, exists := data["Time"]; !exists {
			data["Time"] = time.Now().Format(time.TimeOnly)
		}
	}

	buf := buffers.Get().(*bytes.Buffer)
	defer buffers.Put(buf)

	buf.Reset()
	if err := Parts.ExecuteTemplate(buf, name, data); err != nil {
		return nil
	}

	// make copy to prevent mess of data cos we used sync.Pool
	res := make([]byte, buf.Len())
	copy(res, buf.Bytes())
	return res
}

// MeetRequest renders the accept/cancel prompt for a MEET from an unknown peer.
func MeetRequest(id types.GhostID, alias string) []byte {
	return renderTemplate("meet-request.html", map[string]any{"ID": id, "Alias": alias})
}

// RosterNotice renders a short status line above the roster.
func RosterNotice(text string) []byte {
	return renderTemplate("roster-notice.html", map[string]any{"Text": text})
}

func MessageTo(msgID, text any, peer types.GhostID, alias any, ts time.Time, acked, failed bool, reactions template.HTML) []byte {
	return renderTemplate("msg-to.html", map[string]any{
		"ID": msgID, "Text": text, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Acked": acked, "Failed": failed,
		"Reactions": reactions,
	})
}

func MessageFrom(msgID string, text any, peer types.GhostID, alias any, ts time.Time, reactions template.HTML) []byte {
	return renderTemplate("msg-from.html", map[string]any{
		"ID": msgID, "Text": text, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Reactions": reactions,
	})
}

// MessageDeleted renders a row whose payload was wiped. The direction decides
// the color: own messages use purple, the peer's messages use rose.
func MessageDeleted(msgID string, peer types.GhostID, alias string, ts time.Time, outgoing bool) []byte {
	return messageDeleted(msgID, peer, alias, ts, outgoing, false)
}

// MessageDeletedOOB renders the deleted row for an out-of-band swap over SSE.
func MessageDeletedOOB(msgID string, peer types.GhostID, alias string, ts time.Time, outgoing bool) []byte {
	return messageDeleted(msgID, peer, alias, ts, outgoing, true)
}

func messageDeleted(msgID string, peer types.GhostID, alias string, ts time.Time, outgoing, oob bool) []byte {
	return renderTemplate("msg-deleted.html", map[string]any{
		"ID": msgID, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Out": outgoing, "OOB": oob,
	})
}

func MessageAlert(text string) []byte {
	return renderTemplate("msg-sys.html", map[string]any{"Type": "alert", "Text": text})
}

func MessageInfo(text string) []byte {
	return renderTemplate("msg-sys.html", map[string]any{"Type": "info", "Text": text})
}

func MessageMeet(text string) []byte {
	return renderTemplate("msg-chat.html", map[string]any{"Type": "meet", "Text": text})
}

func MessageSubscribe(text string) []byte {
	return renderTemplate("msg-chat.html", map[string]any{"Type": "subscribe", "Text": text})
}

func MessageUnsubscribe(text string) []byte {
	return renderTemplate("msg-chat.html", map[string]any{"Type": "unsubscribe", "Text": text})
}

func MessageImageFrom(id, bs64, title string, peer types.GhostID, alias string, ts time.Time, reactions template.HTML) []byte {
	return renderTemplate("img-from.html", map[string]any{
		"ID": id, "Bs64": bs64, "Caption": title, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Reactions": reactions,
	})
}

// MessageImageBody renders just the image block used inside a forwarded message.
func MessageImageBody(bs64, title string) []byte {
	return renderTemplate("img-body.html", map[string]any{"Bs64": bs64, "Caption": title})
}

// MessageForwardFrom renders an incoming forward: the attribution line is the
// header, and body is the already sanitized inner content.
func MessageForwardFrom(msgID, note string, body template.HTML, peer types.GhostID, alias string, ts time.Time, reactions template.HTML) []byte {
	return renderTemplate("msg-forward-from.html", map[string]any{
		"ID": msgID, "Note": note, "Body": body, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Reactions": reactions,
	})
}

// MessageForwardTo renders an outgoing forward: the attribution line is the
// header, and body is the already sanitized inner content.
func MessageForwardTo(msgID, note string, body template.HTML, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML) []byte {
	return renderTemplate("msg-forward-to.html", map[string]any{
		"ID": msgID, "Note": note, "Body": body, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Acked": acked, "Failed": failed,
		"Reactions": reactions,
	})
}

func MessageImageTo(id, bs64, title string, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML) []byte {
	return renderTemplate("img-to.html", map[string]any{
		"ID": id, "Bs64": bs64, "Caption": title, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Acked": acked, "Failed": failed,
		"Reactions": reactions,
	})
}

// MessageTech renders an informational log line for the UI log tab.
func MessageTech(text string) []byte {
	return renderTemplate("msg-log.html", map[string]any{"Type": "tech", "Text": text})
}

// MessageWarn renders a warning log line for the UI log tab.
func MessageWarn(text string) []byte {
	return renderTemplate("msg-log.html", map[string]any{"Type": "warn", "Text": text})
}

// MessageError renders an error log line for the UI log tab.
func MessageError(text string) []byte {
	return renderTemplate("msg-log.html", map[string]any{"Type": "error", "Text": text})
}
