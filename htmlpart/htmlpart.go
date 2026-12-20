package htmlpart

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"mime"
	"path/filepath"
	"regexp"
	"strings"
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

// ContactsSynced renders the completed contact-sync status with the restart
// action on Android and manual restart instructions on desktop and web.
func ContactsSynced() []byte {
	return renderTemplate("contacts-synced.html", nil)
}

// RestartScreen renders the completed sync timeline with the restart action
// on Android and manual restart instructions elsewhere.
func RestartScreen() []byte {
	stages := SyncStages(5, "")
	return append(stages, renderTemplate("restart.html", nil)...)
}

// syncStageRow is one row of the onboarding stage timeline.
type syncStageRow struct {
	Label   string
	Done    bool
	Current bool
	Detail  string
}

// SyncStages renders the sequential pairing, contacts, certificates, message
// history and restart stages. completed is the number of finished stages.
func SyncStages(completed int, detail string) []byte {
	labels := []string{"Pairing", "Contacts", "Device certificates", "Messages", "Restart"}
	if completed < 0 {
		completed = 0
	}
	if completed > len(labels) {
		completed = len(labels)
	}
	stages := make([]syncStageRow, 0, len(labels))
	for i, label := range labels {
		current := i == completed && completed < len(labels)
		stages = append(stages, syncStageRow{
			Label: label, Done: i < completed, Current: current,
			Detail: func() string {
				if current {
					return detail
				}
				return ""
			}(),
		})
	}
	return renderTemplate("sync-stages.html", map[string]any{"Stages": stages})
}

// Status renders a short status line. State is "pending", "ok" or "error".
func Status(text, state string) []byte {
	return renderTemplate("status.html", map[string]any{"Text": text, "Class": statusClass(state)})
}

// TransientStatus renders a status that fades out after a short delay and
// removes itself. It is for one-off confirmations, not persistent state.
func TransientStatus(text, state string) []byte {
	return renderTemplate("status.html", map[string]any{
		"Text":  text,
		"Class": statusClass(state) + " dismiss",
	})
}

// statusClass returns the template class for a status state.
func statusClass(state string) string {
	if state == "error" {
		return "input-error"
	}
	return "status " + state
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

// unwrapText returns the template payload of a message body and whether a
// rendered TextBody needs the wide row layout.
func unwrapText(text any) (any, bool) {
	body, ok := text.(TextBody)
	if !ok {
		return text, false
	}
	return body.HTML, body.Wide
}

func messageTo(msgID, text any, peer types.GhostID, alias any, ts time.Time, acked, failed bool, reactions template.HTML, flags rowFlags) []byte {
	text, wide := unwrapText(text)
	if wide {
		flags.wide = true
	}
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
	text, wide := unwrapText(text)
	if wide {
		flags.wide = true
	}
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

// PendingPercent fills a FILE row whose transfer has not reported progress
// yet. It is a placeholder until the transfer service reports real progress.
const PendingPercent = 50

// File is the payload shared by the FILE message rows.
type File struct {
	ID      string
	Name    string
	Size    string
	Caption string
	Percent int
	Ready   bool
	Icon    string
	Media   string
}

// FileMedia returns "audio" or "video" when the browser can use a native media
// element, and an empty string otherwise.
func FileMedia(mimeType string) string {
	mediaType, _, _ := mime.ParseMediaType(mimeType)
	switch {
	case strings.HasPrefix(mediaType, "audio/"):
		return "audio"
	case strings.HasPrefix(mediaType, "video/"):
		return "video"
	default:
		return ""
	}
}

// FileIcon returns the Lucide icon name for a FILE row. It prefers the MIME
// type and falls back to the file extension when the MIME is empty or generic.
func FileIcon(mimeType, name string) string {
	mediaType, _, _ := mime.ParseMediaType(mimeType)
	if icon := mimeIcon(mediaType); icon != "" {
		return icon
	}
	return extIcon(strings.ToLower(filepath.Ext(name)))
}

func mimeIcon(mediaType string) string {
	switch {
	case strings.HasPrefix(mediaType, "image/"):
		return "file-image"
	case strings.HasPrefix(mediaType, "audio/"):
		return "file-audio"
	case strings.HasPrefix(mediaType, "video/"):
		return "file-video"
	case mediaType == "text/csv",
		strings.Contains(mediaType, "spreadsheet"),
		strings.Contains(mediaType, "excel"):
		return "file-spreadsheet"
	case mediaType == "application/pdf",
		strings.HasPrefix(mediaType, "text/"),
		strings.Contains(mediaType, "word"),
		strings.Contains(mediaType, "document"),
		strings.Contains(mediaType, "presentation"):
		return "file-text"
	case strings.Contains(mediaType, "zip"),
		strings.Contains(mediaType, "tar"),
		strings.Contains(mediaType, "gzip"),
		strings.Contains(mediaType, "compressed"),
		strings.Contains(mediaType, "7z"),
		strings.Contains(mediaType, "rar"):
		return "file-archive"
	case strings.Contains(mediaType, "json"),
		strings.Contains(mediaType, "xml"),
		strings.Contains(mediaType, "javascript"):
		return "file-code"
	}
	return ""
}

func extIcon(ext string) string {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return "file-image"
	case ".mp3", ".ogg", ".wav", ".flac", ".m4a", ".opus", ".aac":
		return "file-audio"
	case ".mp4", ".mkv", ".webm", ".mov", ".avi", ".m4v":
		return "file-video"
	case ".pdf", ".doc", ".docx", ".odt", ".rtf", ".txt", ".md", ".ppt", ".pptx", ".odp":
		return "file-text"
	case ".zip", ".tar", ".gz", ".tgz", ".7z", ".rar", ".bz2", ".xz":
		return "file-archive"
	case ".xls", ".xlsx", ".ods", ".csv":
		return "file-spreadsheet"
	case ".json", ".xml", ".yaml", ".yml", ".toml", ".js", ".ts", ".go", ".py", ".rs", ".java", ".c", ".h", ".sh":
		return "file-code"
	default:
		return "file"
	}
}

// iconName defaults a FILE row icon; tests and older callers may leave it empty.
func iconName(icon string) string {
	if icon == "" {
		return "file"
	}
	return icon
}

// MessageFileFrom renders an incoming FILE message row. Percent fills the
// progress bar until the final file is stored; Ready adds the download link and
// the native player for audio and video.
func MessageFileFrom(f File, peer types.GhostID, alias string, ts time.Time, reactions template.HTML) []byte {
	return renderTemplate("file-from.html", rowData(map[string]any{
		"ID": f.ID, "Name": f.Name, "Size": f.Size, "Caption": f.Caption,
		"Percent": f.Percent, "Ready": f.Ready, "Icon": iconName(f.Icon), "Media": f.Media,
		"ShowProgress": !f.Ready,
		"Peer":         peer, "Alias": alias, "Time": ts.Format(time.TimeOnly), "Reactions": reactions,
	}, rowFlags{wide: true}))
}

// MessageFileTo renders an outgoing FILE message row. Percent drives the
// progress bar; at 100 the row says the file was sent and the bar is omitted.
func MessageFileTo(f File, peer types.GhostID, alias string, ts time.Time, acked, failed bool, reactions template.HTML) []byte {
	return renderTemplate("file-to.html", rowData(map[string]any{
		"ID": f.ID, "Name": f.Name, "Size": f.Size, "Caption": f.Caption,
		"Percent": f.Percent, "Icon": iconName(f.Icon), "Media": f.Media,
		"ShowProgress": f.Percent < 100, "Peer": peer, "Alias": alias,
		"Time": ts.Format(time.TimeOnly), "Acked": acked, "Failed": failed, "Reactions": reactions,
	}, rowFlags{wide: true}))
}

// MessageFileReady renders the completed incoming FILE card for an
// out-of-band swap. The card carries the download link, the native media player
// and the final progress bar that fades out and collapses.
func MessageFileReady(f File) []byte {
	return renderTemplate("file-body.html", map[string]any{
		"ID": f.ID, "Name": f.Name, "Size": f.Size, "Caption": f.Caption,
		"Percent": f.Percent, "Ready": f.Ready, "Icon": iconName(f.Icon), "Media": f.Media,
		"ShowProgress": true, "ProgressDone": true, "OOB": true,
	})
}

// MessageFileProgress renders the out-of-band progress bar of a FILE row. Only
// the bar is swapped, so an open message menu is untouched. At 100 the bar
// fades out and collapses instead of staying as a seek-like control.
func MessageFileProgress(id string, percent int) []byte {
	return renderTemplate("file-progress.html", map[string]any{
		"ID":           id,
		"Percent":      percent,
		"ProgressOOB":  true,
		"ProgressDone": percent >= 100,
	})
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
