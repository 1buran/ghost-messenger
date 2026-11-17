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

// rowFlags carries the optional decorations shared by the message rows.
type rowFlags struct {
	redacted bool
	oob      bool
	wide     bool
}

func rowData(data map[string]any, flags rowFlags) map[string]any {
	data["Redacted"] = flags.redacted
	data["OOB"] = flags.oob
	data["Wide"] = flags.wide
	return data
}

func MessageTo(msgID, text any, peer types.GhostID, alias any, ts time.Time, acked, failed bool, reactions template.HTML) []byte {
	return messageTo(msgID, text, peer, alias, ts, acked, failed, reactions, rowFlags{})
}

// MessageToEdited renders an outgoing row whose payload was replaced by an
// edit. redacted adds the marker and oob marks the row for an out-of-band swap
// over SSE.
func MessageToEdited(msgID, text any, peer types.GhostID, alias any, ts time.Time, acked, failed bool, reactions template.HTML, redacted, oob bool) []byte {
	return messageTo(msgID, text, peer, alias, ts, acked, failed, reactions, rowFlags{redacted: redacted, oob: oob})
}

func messageTo(msgID, text any, peer types.GhostID, alias any, ts time.Time, acked, failed bool, reactions template.HTML, flags rowFlags) []byte {
	return renderTemplate("msg-to.html", rowData(map[string]any{
		"ID": msgID, "Text": text, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Acked": acked, "Failed": failed,
		"Reactions": reactions,
	}, flags))
}

func MessageFrom(msgID string, text any, peer types.GhostID, alias any, ts time.Time, reactions template.HTML) []byte {
	return messageFrom(msgID, text, peer, alias, ts, reactions, rowFlags{})
}

// MessageFromEdited renders an incoming row whose payload was replaced by an
// edit. redacted adds the marker and oob marks the row for an out-of-band swap
// over SSE.
func MessageFromEdited(msgID string, text any, peer types.GhostID, alias any, ts time.Time, reactions template.HTML, redacted, oob bool) []byte {
	return messageFrom(msgID, text, peer, alias, ts, reactions, rowFlags{redacted: redacted, oob: oob})
}

// MessageHTMLFrom renders an incoming HTML message as a wide row: the header
// line carries the reactions, and the body takes the full width below it.
func MessageHTMLFrom(msgID string, text any, peer types.GhostID, alias any, ts time.Time, reactions template.HTML) []byte {
	return messageFrom(msgID, text, peer, alias, ts, reactions, rowFlags{wide: true})
}

// MessageHTMLFromEdited renders an edited incoming HTML message as a wide row.
func MessageHTMLFromEdited(msgID string, text any, peer types.GhostID, alias any, ts time.Time, reactions template.HTML, redacted, oob bool) []byte {
	return messageFrom(msgID, text, peer, alias, ts, reactions, rowFlags{wide: true, redacted: redacted, oob: oob})
}

func messageFrom(msgID string, text any, peer types.GhostID, alias any, ts time.Time, reactions template.HTML, flags rowFlags) []byte {
	return renderTemplate("msg-from.html", rowData(map[string]any{
		"ID": msgID, "Text": text, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Reactions": reactions,
	}, flags))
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
		"Reactions": template.HTML(""), "Deleted": true,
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
	return messageImageFrom(id, bs64, title, peer, alias, ts, reactions, rowFlags{})
}

// MessageImageFromEdited renders an incoming image row whose payload was
// replaced by an edit. redacted adds the marker and oob marks the row for an
// out-of-band swap over SSE.
func MessageImageFromEdited(id, bs64, title string, peer types.GhostID, alias string, ts time.Time, reactions template.HTML, redacted, oob bool) []byte {
	return messageImageFrom(id, bs64, title, peer, alias, ts, reactions, rowFlags{redacted: redacted, oob: oob})
}

func messageImageFrom(id, bs64, title string, peer types.GhostID, alias string, ts time.Time, reactions template.HTML, flags rowFlags) []byte {
	return renderTemplate("img-from.html", rowData(map[string]any{
		"ID": id, "Bs64": bs64, "Caption": title, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Reactions": reactions,
	}, flags))
}

// MessageImageBody renders just the image block used inside a forwarded message.
func MessageImageBody(bs64, title string) []byte {
	return renderTemplate("img-body.html", map[string]any{"Bs64": bs64, "Caption": title})
}

// MessageForwardFrom renders an incoming forward: the attribution line is the
// header, and body is the already sanitized inner content.
func MessageForwardFrom(msgID, note string, body template.HTML, peer types.GhostID, alias string, ts time.Time, reactions template.HTML) []byte {
	return messageForwardFrom(msgID, note, body, peer, alias, ts, reactions, rowFlags{})
}

// MessageForwardFromEdited renders an incoming forward whose payload was
// replaced by an edit. redacted adds the marker and oob marks the row for an
// out-of-band swap over SSE.
func MessageForwardFromEdited(msgID, note string, body template.HTML, peer types.GhostID, alias string, ts time.Time, reactions template.HTML, redacted, oob bool) []byte {
	return messageForwardFrom(msgID, note, body, peer, alias, ts, reactions, rowFlags{redacted: redacted, oob: oob})
}

func messageForwardFrom(msgID, note string, body template.HTML, peer types.GhostID, alias string, ts time.Time, reactions template.HTML, flags rowFlags) []byte {
	return renderTemplate("msg-forward-from.html", rowData(map[string]any{
		"ID": msgID, "Note": note, "Body": body, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Reactions": reactions,
	}, flags))
}

// MessageForwardTo renders an outgoing forward: the attribution line is the
// header, and body is the already sanitized inner content.
func MessageForwardTo(msgID, note string, body template.HTML, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML) []byte {
	return messageForwardTo(msgID, note, body, peer, alias, ts, acked, failed, reactions, rowFlags{})
}

// MessageForwardToEdited renders an outgoing forward whose payload was
// replaced by an edit. redacted adds the marker and oob marks the row for an
// out-of-band swap over SSE.
func MessageForwardToEdited(msgID, note string, body template.HTML, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML, redacted, oob bool) []byte {
	return messageForwardTo(msgID, note, body, peer, alias, ts, acked, failed, reactions, rowFlags{redacted: redacted, oob: oob})
}

func messageForwardTo(msgID, note string, body template.HTML, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML, flags rowFlags) []byte {
	return renderTemplate("msg-forward-to.html", rowData(map[string]any{
		"ID": msgID, "Note": note, "Body": body, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Acked": acked, "Failed": failed,
		"Reactions": reactions,
	}, flags))
}

func MessageImageTo(id, bs64, title string, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML) []byte {
	return messageImageTo(id, bs64, title, peer, alias, ts, acked, failed, reactions, rowFlags{})
}

// MessageImageToEdited renders an outgoing image row whose payload was
// replaced by an edit. redacted adds the marker and oob marks the row for an
// out-of-band swap over SSE.
func MessageImageToEdited(id, bs64, title string, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML, redacted, oob bool) []byte {
	return messageImageTo(id, bs64, title, peer, alias, ts, acked, failed, reactions, rowFlags{redacted: redacted, oob: oob})
}

func messageImageTo(id, bs64, title string, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML, flags rowFlags) []byte {
	return renderTemplate("img-to.html", rowData(map[string]any{
		"ID": id, "Bs64": bs64, "Caption": title, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Acked": acked, "Failed": failed,
		"Reactions": reactions,
	}, flags))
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
