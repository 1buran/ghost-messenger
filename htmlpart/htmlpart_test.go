package htmlpart

import (
	"bytes"
	"html/template"
	"regexp"
	"strings"
	"testing"
	"time"
)

var testTime = time.Date(2026, time.October, 20, 12, 34, 0, 0, time.Local)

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
		"msg-forward-from.html", "msg-forward-to.html", "msg-log.html",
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

func TestMessageTemplates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		html []byte
		want string
	}{
		{name: "message to", html: MessageTo("id-1", "hello", "ghost-1", "Alice", testTime, false, false), want: "hello"},
		{name: "message to failed", html: MessageTo("id-1", "hello", "ghost-1", "Alice", testTime, false, true), want: "failed"},
		{name: "message from", html: MessageFrom("id-1", "hello", "ghost-1", "Alice", testTime), want: "hello"},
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

	from := MessageImageFrom("id-1", "AQID", "pic", "ghost-1", "Alice", testTime)
	if !bytes.Contains(from, []byte("AQID")) || !bytes.Contains(from, []byte("Alice")) {
		t.Fatalf("❌ MessageImageFrom = %s, want it to contain the image data and alias", from)
	}

	to := MessageImageTo("id-1", "AQID", "pic", "ghost-1", "Alice", testTime, false, false)
	if !bytes.Contains(to, []byte("id-1")) || !bytes.Contains(to, []byte("pic")) {
		t.Fatalf("❌ MessageImageTo = %s, want it to contain the id and caption", to)
	}
}

func TestForwardTemplates(t *testing.T) {
	t.Parallel()

	note := "Forwarded from Alice · 15:25"
	body := template.HTML("<div class=\"post\">digest</div>")

	from := MessageForwardFrom("id-1", note, body, "ghost-1", "Alice", testTime)
	if !bytes.Contains(from, []byte(note)) || !bytes.Contains(from, []byte("digest")) {
		t.Fatalf("❌ MessageForwardFrom = %s, want the note and the inner body", from)
	}
	if !bytes.Contains(from, []byte(`data-msg-id="id-1"`)) {
		t.Fatalf("❌ MessageForwardFrom = %s, want the message id", from)
	}

	to := MessageForwardTo("id-2", note, body, "ghost-1", "Alice", testTime, true, false)
	if !bytes.Contains(to, []byte(note)) || !bytes.Contains(to, []byte("digest")) {
		t.Fatalf("❌ MessageForwardTo = %s, want the note and the inner body", to)
	}
	if !bytes.Contains(to, []byte("ack")) {
		t.Fatalf("❌ MessageForwardTo = %s, want the ack state", to)
	}
}
