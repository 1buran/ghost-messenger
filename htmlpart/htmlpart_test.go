package htmlpart

import (
	"bytes"
	"html/template"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/types"
)

var testTime = time.Date(2026, time.October, 20, 12, 34, 0, 0, time.Local)

const editedMarker = `<span class="note" role="img" aria-label="edited" title="edited"><i data-lucide="pencil-line"></i></span>`

func TestForceOneLine(t *testing.T) {
	t.Parallel()

	got := ForceOneLine([]byte("a\n  b   c  >  <  d"))
	want := []byte("a b c >< d")
	if !bytes.Equal(got, want) {
		t.Fatalf("❌ ForceOneLine = %q, want %q", got, want)
	}
}

func TestForceOneLineEmpty(t *testing.T) {
	t.Parallel()

	if got := ForceOneLine(nil); len(got) != 0 {
		t.Fatalf("❌ ForceOneLine(nil) = %q, want empty", got)
	}
}

func TestLoadParts(t *testing.T) {
	t.Parallel()

	parts, err := LoadParts()
	if err != nil {
		t.Fatal("❌", err)
	}
	if parts == nil {
		t.Fatal("❌ LoadParts returned a nil template")
	}

	for _, name := range []string{
		"meet-request.html",
		"msg-to.html", "msg-from.html",
		"msg-sys.html", "msg-chat.html", "img-from.html", "img-to.html", "img-body.html",
		"file-from.html", "file-body.html", "file-to.html", "file-body-to.html", "file-progress.html",
		"msg-forward-from.html", "msg-forward-to.html", "msg-deleted.html",
		"msg-log.html", "msg-meta.html", "reactions.html",
	} {
		if parts.Lookup(name) == nil {
			t.Fatalf("❌ template %q was not loaded", name)
		}
	}
}

func TestMeetRequestTemplate(t *testing.T) {
	t.Parallel()

	html := MeetRequest("AbCdEf12345", "Alice")
	for _, want := range []string{
		"ghost-AbCdEf12345",
		"Alice",
		`hx-post="/meet/accept"`,
		`hx-vals='{"id":"AbCdEf12345"}'`,
		`hx-post="/meet/decline"`,
		`hx-target="#meet-request"`,
		`aria-label="Close without answering"`,
		"> decline </button>",
	} {
		if !bytes.Contains(html, []byte(want)) {
			t.Errorf("❌ MeetRequest() = %s, want it to contain %q", html, want)
		}
	}
}

func TestRosterNoticeTemplate(t *testing.T) {
	t.Parallel()

	html := RosterNotice("Meet request sent")
	if !bytes.Contains(html, []byte("Meet request sent")) {
		t.Fatalf("❌ RosterNotice() = %s, want the notice text", html)
	}
}

func TestStatusTemplate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		state string
		class string
	}{
		{state: "pending", class: `class="status pending"`},
		{state: "ok", class: `class="status ok"`},
		{state: "error", class: `class="input-error"`},
	}
	for _, tt := range tests {
		t.Run(tt.state, func(t *testing.T) {
			t.Parallel()
			html := Status("status text", tt.state)
			for _, want := range []string{tt.class, `hx-on:animationend="this.remove()"`} {
				if !bytes.Contains(html, []byte(want)) {
					t.Fatalf("❌ Status() = %s, want %q", html, want)
				}
			}
		})
	}
}

func TestTransientStatusTemplate(t *testing.T) {
	t.Parallel()

	html := TransientStatus("status text", "ok")
	for _, want := range []string{
		`class="status ok dismiss"`,
		`hx-on:animationend="this.remove()"`,
	} {
		if !bytes.Contains(html, []byte(want)) {
			t.Fatalf("❌ TransientStatus() = %s, want %q", html, want)
		}
	}
}

func TestMessageTemplates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		html []byte
		want string
	}{
		{name: "message to", html: MessageTo("id-1", "hello", "ghost-1", "Alice", testTime, false, false, ""), want: "hello"},
		{name: "message to failed", html: MessageTo("id-1", "hello", "ghost-1", "Alice", testTime, false, true, ""), want: "failed"},
		{name: "message from", html: MessageFrom("id-1", "hello", "ghost-1", "Alice", testTime, ""), want: "hello"},
		{name: "message alert", html: MessageAlert("alert"), want: "alert"},
		{name: "message info", html: MessageInfo("info"), want: "info"},
		{name: "message meet", html: MessageMeet("meet"), want: "meet"},
		{name: "message subscribe", html: MessageSubscribe("sub"), want: "sub"},
		{name: "message unsubscribe", html: MessageUnsubscribe("unsub"), want: "unsub"},
		{name: "message tech", html: MessageTech("tech"), want: "tech"},
		{name: "message warn", html: MessageWarn("warn"), want: "warn"},
		{name: "message error", html: MessageError("error"), want: "error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !strings.Contains(string(tt.html), tt.want) {
				t.Fatalf("❌ %s = %s, want it to contain %q", tt.name, tt.html, tt.want)
			}
		})
	}
}

func TestReactionsHTML(t *testing.T) {
	t.Parallel()

	got := ReactionsHTML(map[types.GhostID]string{"peer-1": "heart", "me": "heart"})
	for _, want := range []string{
		`class="reactions"`,
		`data-reactions="`,
		`data-code="heart"`,
		`hx-post="/react/toggle"`,
		`hx-trigger="click[!this.closest(`,
		`hx-vals="js:{...reactionVals(this,`,
		`hx-swap="none"`,
		`❤️<span class="reaction-count">2</span>`,
		`aria-label="Reaction red heart"`,
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("❌ ReactionsHTML() = %s, want it to contain %q", got, want)
		}
	}
}

func TestReactionsHTMLEmpty(t *testing.T) {
	t.Parallel()

	if got := ReactionsHTML(nil); got != "" {
		t.Fatalf("❌ ReactionsHTML(nil) = %q, want empty", got)
	}
}

func TestReactionsHTMLFallback(t *testing.T) {
	t.Parallel()

	got := ReactionsHTML(map[types.GhostID]string{"peer-1": "retired"})
	for _, want := range []string{`data-code="retired"`, ":retired:"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("❌ ReactionsHTML() = %s, want it to contain %q", got, want)
		}
	}
}

func TestMessageFromIncludesReactions(t *testing.T) {
	t.Parallel()

	reactions := ReactionsHTML(map[types.GhostID]string{"peer-1": "joy"})
	got := MessageFrom("id-1", "hello", "ghost-1", "Alice", testTime, reactions)
	for _, want := range []string{
		"😂",
		`data-msg-id="id-1"`,
		`data-peer="ghost-1"`,
	} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("❌ MessageFrom() = %s, want %q", got, want)
		}
	}
	for _, unwanted := range []string{`name="messageID"`, `name="targetID"`} {
		if strings.Contains(string(got), unwanted) {
			t.Fatalf("❌ MessageFrom() = %s, want no %q", got, unwanted)
		}
	}
}

func TestMessageHTMLFromWideRow(t *testing.T) {
	t.Parallel()

	got := MessageHTMLFrom("id-1", template.HTML(`<div class="post">digest</div>`), "ghost-1", "Alice", testTime, "")
	for _, want := range []string{
		`class="msg-chat is-in flex-wrap"`,
		`class="msg-meta"`,
		`class="txt basis-full"`,
		`<div class="post">digest</div>`,
	} {
		if !bytes.Contains(got, []byte(want)) {
			t.Fatalf("❌ MessageHTMLFrom() = %s, want %q", got, want)
		}
	}
	meta := bytes.Index(got, []byte(`class="msg-meta"`))
	txt := bytes.Index(got, []byte(`class="txt basis-full"`))
	if meta == -1 || txt == -1 || meta > txt {
		t.Fatalf("❌ MessageHTMLFrom() = %s, want the meta before the body", got)
	}

	plain := MessageFrom("id-2", "hello", "ghost-1", "Alice", testTime, "")
	if bytes.Contains(plain, []byte("flex-wrap")) || bytes.Contains(plain, []byte("basis-full")) {
		t.Fatalf("❌ MessageFrom() = %s, want the inline row", plain)
	}

	edited := MessageHTMLFromEdited("id-3", template.HTML(`<div class="post">digest</div>`), "ghost-1", "Alice", testTime, "", true, true)
	for _, want := range []string{
		`class="msg-chat is-in flex-wrap"`,
		`class="txt basis-full"`,
		`hx-swap-oob="outerHTML"`,
		editedMarker,
	} {
		if !bytes.Contains(edited, []byte(want)) {
			t.Fatalf("❌ MessageHTMLFromEdited() = %s, want %q", edited, want)
		}
	}
}

func TestMessageTextWideRow(t *testing.T) {
	t.Parallel()

	body := RenderText("hello\n[go]\nif x {\n}\n[/]")

	from := MessageFrom("id-1", body, "ghost-1", "Alice", testTime, "")
	for _, want := range []string{
		`class="msg-chat is-in flex-wrap"`,
		`class="msg-meta"`,
		`class="txt basis-full"`,
		`<div class="msg-code" data-tag="go" data-lang="go">`,
	} {
		if !bytes.Contains(from, []byte(want)) {
			t.Fatalf("❌ MessageFrom() = %s, want %q", from, want)
		}
	}

	to := MessageTo("id-2", body, "ghost-1", "Alice", testTime, true, false, "")
	for _, want := range []string{
		`class="msg-chat is-out ack flex-wrap"`,
		`class="msg-meta"`,
		`class="ack-status"`,
		`class="txt basis-full"`,
		`<div class="msg-code" data-tag="go" data-lang="go">`,
	} {
		if !bytes.Contains(to, []byte(want)) {
			t.Fatalf("❌ MessageTo() = %s, want %q", to, want)
		}
	}
	ack := bytes.Index(to, []byte(`class="ack-status"`))
	txt := bytes.Index(to, []byte(`class="txt basis-full"`))
	if ack == -1 || txt == -1 || ack > txt {
		t.Fatalf("❌ MessageTo() = %s, want the ack before the code body", to)
	}

	editedFrom := MessageFromEdited("id-3", body, "ghost-1", "Alice", testTime, "", true, true)
	for _, want := range []string{
		`class="msg-chat is-in flex-wrap"`,
		`class="txt basis-full"`,
		`hx-swap-oob="outerHTML"`,
		editedMarker,
		`<div class="msg-code" data-tag="go" data-lang="go">`,
	} {
		if !bytes.Contains(editedFrom, []byte(want)) {
			t.Fatalf("❌ MessageFromEdited() = %s, want %q", editedFrom, want)
		}
	}

	editedTo := MessageToEdited("id-4", body, "ghost-1", "Alice", testTime, false, false, "", false, true)
	for _, want := range []string{
		`class="msg-chat is-out flex-wrap"`,
		`class="txt basis-full"`,
		`hx-swap-oob="outerHTML"`,
		`<div class="msg-code" data-tag="go" data-lang="go">`,
	} {
		if !bytes.Contains(editedTo, []byte(want)) {
			t.Fatalf("❌ MessageToEdited() = %s, want %q", editedTo, want)
		}
	}
}

func TestTechnicalMessagesHaveTimestamp(t *testing.T) {
	t.Parallel()

	tests := map[string][]byte{
		"alert":       MessageAlert("alert"),
		"info":        MessageInfo("info"),
		"meet":        MessageMeet("meet"),
		"subscribe":   MessageSubscribe("subscribe"),
		"unsubscribe": MessageUnsubscribe("unsubscribe"),
		"tech":        MessageTech("tech"),
		"warn":        MessageWarn("warn"),
		"error":       MessageError("error"),
	}
	timePattern := regexp.MustCompile(`\d{2}:\d{2}:\d{2}`)

	for name, html := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if !timePattern.Match(html) {
				t.Fatalf("❌ %s has no timestamp: %s", name, html)
			}
		})
	}
}

func TestMessageImageTemplates(t *testing.T) {
	t.Parallel()

	from := MessageImageFrom("id-1", "AQID", "pic", "ghost-1", "Alice", testTime, "")
	if !bytes.Contains(from, []byte("AQID")) || !bytes.Contains(from, []byte("Alice")) {
		t.Fatalf("❌ MessageImageFrom = %s, want it to contain the image data and alias", from)
	}

	to := MessageImageTo("id-1", "AQID", "pic", "ghost-1", "Alice", testTime, false, false, "")
	if !bytes.Contains(to, []byte("id-1")) || !bytes.Contains(to, []byte("pic")) {
		t.Fatalf("❌ MessageImageTo = %s, want it to contain the id and caption", to)
	}
}

func TestMessageFileFrom(t *testing.T) {
	t.Parallel()

	receiving := MessageFileFrom(File{
		ID: "id-1", Name: "film.mkv", Size: "18.00 GB",
		Caption: "the film", Percent: 50, Icon: "file-video",
	}, "ghost-1", "Alice", testTime, "")
	for _, want := range []string{
		`class="msg-chat is-in flex-wrap"`,
		`data-msg-id="id-1"`,
		`data-peer="ghost-1"`,
		`id="file-body-id-1"`,
		`id="file-progress-id-1"`,
		`data-lucide="file-video"`,
		`max="100" value="50"`,
		"film.mkv",
		"18.00 GB",
		"the film",
		"receiving…",
	} {
		if !bytes.Contains(receiving, []byte(want)) {
			t.Errorf("❌ receiving file row = %s, want %q", receiving, want)
		}
	}
	if bytes.Contains(receiving, []byte(`href="/file/id-1"`)) {
		t.Fatalf("❌ receiving file row = %s, want no download link", receiving)
	}

	ready := MessageFileFrom(File{
		ID: "id-1", Name: "film.mkv", Size: "18.00 GB", Percent: 100, Ready: true,
		Icon: "file-video", Media: "video",
	}, "ghost-1", "Alice", testTime, "")
	for _, want := range []string{
		`id="file-body-id-1"`,
		`data-lucide="file-video"`,
		`href="/file/id-1"`,
		`download`,
		`<video controls`,
		`src="/file/id-1"`,
		`playsinline`,
		`msg-file-media-error`,
		`cannot decode this video`,
		`Download and open it in VLC or MPV`,
	} {
		if !bytes.Contains(ready, []byte(want)) {
			t.Errorf("❌ ready file row = %s, want %q", ready, want)
		}
	}
	if bytes.Contains(ready, []byte("receiving…")) {
		t.Fatalf("❌ ready file row = %s, want no receiving label", ready)
	}
	if bytes.Contains(ready, []byte("file-progress-id-1")) {
		t.Fatalf("❌ ready file row = %s, want no progress bar", ready)
	}

	plain := MessageFileFrom(File{
		ID: "id-2", Name: "doc.pdf", Size: "1.00 KB", Percent: 100, Ready: true,
		Icon: "file-text",
	}, "ghost-1", "Alice", testTime, "")
	for _, unwanted := range []string{
		"file-progress-id-2", "<audio", "<video", "msg-file-media-error",
	} {
		if bytes.Contains(plain, []byte(unwanted)) {
			t.Fatalf("❌ ready non-media row = %s, want no %q", plain, unwanted)
		}
	}
	if !bytes.Contains(plain, []byte(`href="/file/id-2"`)) {
		t.Fatalf("❌ ready non-media row = %s, want a download link", plain)
	}
}

func TestMessageFileTo(t *testing.T) {
	t.Parallel()

	sending := MessageFileTo(File{
		ID: "id-1", Name: "film.mkv", Size: "18.00 GB",
		Caption: "the film", Percent: 42, Icon: "file-video",
	}, "ghost-1", "Alice", testTime, false, false, "")
	for _, want := range []string{
		`class="msg-chat is-out flex-wrap"`,
		`data-msg-id="id-1"`,
		`id="file-progress-id-1"`,
		`data-lucide="file-video"`,
		`max="100" value="42"`,
		"film.mkv",
		"the film",
		"sending…",
	} {
		if !bytes.Contains(sending, []byte(want)) {
			t.Errorf("❌ outgoing file row = %s, want %q", sending, want)
		}
	}
	if bytes.Contains(sending, []byte(`href="/file/id-1"`)) {
		t.Fatalf("❌ outgoing file row = %s, want no download link", sending)
	}

	sent := MessageFileTo(File{
		ID: "id-1", Name: "film.mkv", Size: "18.00 GB", Percent: 100,
	}, "ghost-1", "Alice", testTime, false, false, "")
	if !bytes.Contains(sent, []byte("sent")) {
		t.Errorf("❌ sent file row = %s, want sent", sent)
	}
	if bytes.Contains(sent, []byte("file-progress-id-1")) {
		t.Fatalf("❌ sent file row = %s, want no progress bar", sent)
	}
}

func TestMessageFileProgress(t *testing.T) {
	t.Parallel()

	got := MessageFileProgress("id-1", 42)
	for _, want := range []string{
		`id="file-progress-id-1"`,
		`max="100" value="42"`,
		`hx-swap-oob="outerHTML:#file-progress-id-1"`,
	} {
		if !bytes.Contains(got, []byte(want)) {
			t.Fatalf("❌ progress = %s, want %q", got, want)
		}
	}
	if bytes.Contains(got, []byte("is-done")) {
		t.Fatalf("❌ progress = %s, want no done class before completion", got)
	}

	done := MessageFileProgress("id-1", 100)
	for _, want := range []string{
		`max="100" value="100"`,
		`is-done`,
		`hx-swap-oob="outerHTML:#file-progress-id-1"`,
	} {
		if !bytes.Contains(done, []byte(want)) {
			t.Fatalf("❌ done progress = %s, want %q", done, want)
		}
	}
}

func TestFileMedia(t *testing.T) {
	t.Parallel()

	tests := []struct{ mime, want string }{
		{"audio/mpeg", "audio"},
		{"video/mp4", "video"},
		{"application/octet-stream", ""},
		{"image/png", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := FileMedia(tt.mime); got != tt.want {
			t.Errorf("❌ FileMedia(%q) = %q, want %q", tt.mime, got, tt.want)
		}
	}
}

func TestFileIcon(t *testing.T) {
	t.Parallel()

	tests := []struct{ mime, name, want string }{
		{"image/png", "x.png", "file-image"},
		{"audio/mpeg", "x.mp3", "file-audio"},
		{"video/x-matroska", "film.mkv", "file-video"},
		{"application/pdf", "doc.pdf", "file-text"},
		{"text/plain", "notes.txt", "file-text"},
		{"text/csv", "table.csv", "file-spreadsheet"},
		{"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "table.xlsx", "file-spreadsheet"},
		{"application/zip", "archive.zip", "file-archive"},
		{"application/json", "data.json", "file-code"},
		{"application/octet-stream", "film.mkv", "file-video"},
		{"", "unknown.bin", "file"},
	}
	for _, tt := range tests {
		if got := FileIcon(tt.mime, tt.name); got != tt.want {
			t.Errorf("❌ FileIcon(%q, %q) = %q, want %q", tt.mime, tt.name, got, tt.want)
		}
	}
}

func TestMessageFileReady(t *testing.T) {
	t.Parallel()

	got := MessageFileReady(File{
		ID: "id-1", Name: "song.mp3", Size: "9.00 MB", Caption: "the song",
		Percent: 100, Ready: true, Icon: "file-audio", Media: "audio",
	})
	for _, want := range []string{
		`id="file-body-id-1"`,
		`hx-swap-oob="outerHTML:#file-body-id-1"`,
		`data-lucide="file-audio"`,
		`href="/file/id-1"`,
		`max="100" value="100"`,
		`is-done`,
		`<audio controls`,
		`src="/file/id-1"`,
		`msg-file-media-error`,
		`cannot play this audio`,
		`Download and open it in VLC or MPV`,
		"the song",
	} {
		if !bytes.Contains(got, []byte(want)) {
			t.Fatalf("❌ ready card = %s, want %q", got, want)
		}
	}
	if bytes.Contains(got, []byte("receiving…")) {
		t.Fatalf("❌ ready card = %s, want no receiving label", got)
	}
}

func TestMessageDeletedTemplate(t *testing.T) {
	t.Parallel()

	incoming := MessageDeleted("id-1", "ghost-1", "Alice", testTime, false)
	for _, want := range []string{
		`class="msg-chat is-in deleted"`,
		`data-msg-id="id-1"`,
		`data-peer="ghost-1"`,
		`class="msg-meta"`,
		`data-lucide="x"`,
		"Alice",
		"This message was deleted",
	} {
		if !bytes.Contains(incoming, []byte(want)) {
			t.Errorf("❌ incoming deleted row = %s, want %q", incoming, want)
		}
	}
	for _, unwanted := range []string{"ack-status", "reactions", "pencil-line", "hx-swap-oob", "x-init"} {
		if bytes.Contains(incoming, []byte(unwanted)) {
			t.Fatalf("❌ incoming deleted row = %s, want no %q", incoming, unwanted)
		}
	}

	outgoing := MessageDeleted("id-2", "ghost-1", "Alice", testTime, true)
	if !bytes.Contains(outgoing, []byte(`class="msg-chat is-out deleted"`)) {
		t.Fatalf("❌ outgoing deleted row = %s, want the is-out class", outgoing)
	}

	oob := MessageDeletedOOB("id-3", "ghost-1", "Alice", testTime, false)
	for _, want := range []string{
		`hx-swap-oob="outerHTML"`,
		`x-init="if (messageMenu.id === 'id-3')`,
		`id="msg-id-3"`,
	} {
		if !bytes.Contains(oob, []byte(want)) {
			t.Errorf("❌ OOB deleted row = %s, want %q", oob, want)
		}
	}
}

func TestEditedMessageTemplates(t *testing.T) {
	t.Parallel()

	outgoing := MessageToEdited("id-1", template.HTML("new"), "ghost-1", "Alice", testTime, true, false, "", true, false)
	for _, want := range []string{
		`class="msg-chat is-out ack"`,
		`data-msg-id="id-1"`,
		`class="name"`,
		editedMarker,
		"new",
	} {
		if !bytes.Contains(outgoing, []byte(want)) {
			t.Errorf("❌ edited outgoing row = %s, want %q", outgoing, want)
		}
	}
	if bytes.Contains(outgoing, []byte("hx-swap-oob")) {
		t.Fatalf("❌ edited outgoing row = %s, want no OOB attribute", outgoing)
	}

	incoming := MessageFromEdited("id-2", template.HTML("new"), "ghost-1", "Alice", testTime, "", true, false)
	for _, want := range []string{
		`class="msg-chat is-in"`,
		editedMarker,
		"new",
	} {
		if !bytes.Contains(incoming, []byte(want)) {
			t.Errorf("❌ edited incoming row = %s, want %q", incoming, want)
		}
	}

	oob := MessageFromEdited("id-3", template.HTML("new"), "ghost-1", "Alice", testTime, "", true, true)
	for _, want := range []string{
		`hx-swap-oob="outerHTML"`,
		`x-init="if (messageMenu.id === 'id-3')`,
		"closeEdit",
		editedMarker,
	} {
		if !bytes.Contains(oob, []byte(want)) {
			t.Errorf("❌ OOB edited row = %s, want %q", oob, want)
		}
	}

	queued := MessageToEdited("id-4", template.HTML("new"), "ghost-1", "Alice", testTime, false, false, "", false, true)
	if !bytes.Contains(queued, []byte(`hx-swap-oob="outerHTML"`)) {
		t.Fatalf("❌ OOB queued row = %s, want the OOB attribute", queued)
	}
	if bytes.Contains(queued, []byte(editedMarker)) {
		t.Fatalf("❌ OOB queued row = %s, want no edit marker", queued)
	}

	image := MessageImageToEdited("id-5", "AQID", "pic", "ghost-1", "Alice", testTime, true, false, "", true, false)
	if !bytes.Contains(image, []byte(editedMarker)) ||
		!bytes.Contains(image, []byte("AQID")) {
		t.Fatalf("❌ edited image row = %s, want the edit marker and image data", image)
	}

	forward := MessageForwardToEdited("id-6", "Forwarded", template.HTML("<b>body</b>"), "ghost-1", "Alice", testTime, true, false, "", true, false)
	if !bytes.Contains(forward, []byte(editedMarker)) ||
		!bytes.Contains(forward, []byte("<b>body</b>")) {
		t.Fatalf("❌ edited forward row = %s, want the edit marker and body", forward)
	}
}

func TestEditedMetaOrder(t *testing.T) {
	t.Parallel()

	reactions := ReactionsHTML(map[types.GhostID]string{"peer-1": "heart"})
	row := MessageToEdited("id-1", template.HTML("new"), "ghost-1", "Alice", testTime, true, false, reactions, true, false)

	note := bytes.Index(row, []byte(editedMarker))
	reaction := bytes.Index(row, []byte(`class="reactions"`))
	ack := bytes.Index(row, []byte(`class="ack-status"`))
	if note < 0 || reaction < 0 || ack < 0 {
		t.Fatalf("❌ edited row = %s, want marker, reactions and ack", row)
	}
	if reaction > note || note > ack {
		t.Fatalf("❌ edited row order reactions=%d note=%d ack=%d, want reactions < note < ack: %s",
			reaction, note, ack, row)
	}

	noReactions := MessageToEdited("id-2", template.HTML("new"), "ghost-1", "Alice", testTime, true, false, "", true, false)
	note = bytes.Index(noReactions, []byte(editedMarker))
	ack = bytes.Index(noReactions, []byte(`class="ack-status"`))
	if note < 0 || ack < 0 || note > ack {
		t.Fatalf("❌ edited row order note=%d ack=%d, want the marker before ack: %s",
			note, ack, noReactions)
	}
}

func TestForwardTemplates(t *testing.T) {
	t.Parallel()

	note := "Forwarded from Alice · 15:25"
	body := template.HTML("<div class=\"post\">digest</div>")

	from := MessageForwardFrom("id-1", note, body, "ghost-1", "Alice", testTime, "")
	if !bytes.Contains(from, []byte(note)) || !bytes.Contains(from, []byte("digest")) {
		t.Fatalf("❌ MessageForwardFrom = %s, want the note and the inner body", from)
	}
	if !bytes.Contains(from, []byte(`data-msg-id="id-1"`)) {
		t.Fatalf("❌ MessageForwardFrom = %s, want the message id", from)
	}

	to := MessageForwardTo("id-2", note, body, "ghost-1", "Alice", testTime, true, false, "")
	if !bytes.Contains(to, []byte(note)) || !bytes.Contains(to, []byte("digest")) {
		t.Fatalf("❌ MessageForwardTo = %s, want the note and the inner body", to)
	}
	if !bytes.Contains(to, []byte("ack")) {
		t.Fatalf("❌ MessageForwardTo = %s, want the ack state", to)
	}
}
