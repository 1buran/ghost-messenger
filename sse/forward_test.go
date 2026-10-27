package sse

import (
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
)

func TestForwardBodyRendersByType(t *testing.T) {
	t.Parallel()

	text := string(ForwardBody(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "<b>hi</b>\nline2",
	}))
	if !strings.Contains(text, "&lt;b&gt;hi&lt;/b&gt;<br>line2") {
		t.Fatalf("❌ TEXT body = %q, want escaped text with a line break", text)
	}

	html := string(ForwardBody(&protocol.GhostMessage{
		Type: protocol.GhostMessage_HTML,
		Text: `<div>digest</div><script>alert(1)</script>`,
	}))
	if !strings.Contains(html, "<div>digest</div>") || strings.Contains(html, "<script>") {
		t.Fatalf("❌ HTML body = %q, want a sanitized digest", html)
	}

	image := string(ForwardBody(&protocol.GhostMessage{
		Type: protocol.GhostMessage_IMAGE,
		Blob: []byte{1, 2, 3},
		Text: "pic",
	}))
	if !strings.Contains(image, "AQID") || !strings.Contains(image, "pic") {
		t.Fatalf("❌ IMAGE body = %q, want the image data and caption", image)
	}
}
