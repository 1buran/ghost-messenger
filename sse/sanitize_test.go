package sse

import (
	"strings"
	"testing"
)

func TestSanitizeRemovesScripts(t *testing.T) {
	t.Parallel()

	got := Sanitize(`<p>hello</p><script>alert("xss")</script>`)
	if strings.Contains(got, "script") {
		t.Fatalf("❌ Sanitize kept the script tag: %s", got)
	}
	if !strings.Contains(got, "hello") {
		t.Fatalf("❌ Sanitize dropped the safe content: %s", got)
	}
}

func TestSanitizeKeepsAllowedTags(t *testing.T) {
	t.Parallel()

	got := Sanitize(`<div class="box"><a href="https://example.com" target="_blank">link</a><img src="https://example.com/a.png"></div>`)

	for _, want := range []string{"<div", `class="box"`, "<a", `href="https://example.com"`, "<img"} {
		if !strings.Contains(got, want) {
			t.Fatalf("❌ Sanitize result = %s, want it to contain %q", got, want)
		}
	}
}

func TestSanitizeAllowsMagnetURLs(t *testing.T) {
	t.Parallel()

	got := Sanitize(`<a href="magnet:?xt=urn:btih:abcdef">download</a>`)
	if !strings.Contains(got, `href="magnet:?xt=urn:btih:abcdef"`) {
		t.Fatalf("❌ Sanitize dropped the magnet link: %s", got)
	}
}

func TestSanitizeRemovesJavascriptURLs(t *testing.T) {
	t.Parallel()

	got := Sanitize(`<a href="javascript:alert(1)">click</a>`)
	if strings.Contains(got, "javascript:") {
		t.Fatalf("❌ Sanitize kept a javascript URL: %s", got)
	}
}

func TestSanitizeKeepsBotButton(t *testing.T) {
	t.Parallel()

	got := Sanitize(`<button type="button" class="bot-button" value="/search --next" onclick="alert(1)">next</button>`)
	want := `<button type="button" class="bot-button" value="/search --next">next</button>`
	if got != want {
		t.Fatalf("❌ Sanitize = %q, want %q", got, want)
	}

	got = Sanitize(`<button type="button" class="bot-button success" value="/search --next">next</button>`)
	want = `<button type="button" class="bot-button success" value="/search --next">next</button>`
	if got != want {
		t.Fatalf("❌ Sanitize variant = %q, want %q", got, want)
	}
}

func TestSanitizeDropsInvalidBotButtonAttrs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "submit type",
			in:   `<button type="submit" class="bot-button" value="/search --next">next</button>`,
			want: `<button class="bot-button" value="/search --next">next</button>`,
		},
		{
			name: "plain text value",
			in:   `<button type="button" class="bot-button" value="hello">next</button>`,
			want: `<button type="button" class="bot-button">next</button>`,
		},
		{
			name: "javascript value",
			in:   `<button type="button" class="bot-button" value="javascript:alert(1)">next</button>`,
			want: `<button type="button" class="bot-button">next</button>`,
		},
		{
			name: "repeated space",
			in:   `<button type="button" class="bot-button" value="/search  --next">next</button>`,
			want: `<button type="button" class="bot-button">next</button>`,
		},
		{
			name: "newline in value",
			in:   "<button type=\"button\" class=\"bot-button\" value=\"/search\n--next\">next</button>",
			want: `<button type="button" class="bot-button">next</button>`,
		},
		{
			name: "leading space in value",
			in:   `<button type="button" class="bot-button" value=" /search --next">next</button>`,
			want: `<button type="button" class="bot-button">next</button>`,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Sanitize(tt.in); got != tt.want {
				t.Fatalf("❌ Sanitize = %q, want %q", got, tt.want)
			}
		})
	}
}
