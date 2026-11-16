package htmlpart

import (
	"html"
	"html/template"
	"strings"
)

// quoteLine reports whether line begins a manual ">" quote and returns its
// content. The marker is ">" with an optional following space.
func quoteLine(line string) (string, bool) {
	if !strings.HasPrefix(line, ">") {
		return "", false
	}
	line = strings.TrimPrefix(line, ">")
	return strings.TrimPrefix(line, " "), true
}

// TextHTML escapes a plain-text body and renders its contiguous leading block
// of ">" lines as a quote. A ">" line after the body stays text.
func TextHTML(text string) template.HTML {
	var b strings.Builder

	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	quoted := 0
	for quoted < len(lines) {
		if _, ok := quoteLine(lines[quoted]); !ok {
			break
		}
		quoted++
	}

	if quoted > 0 {
		b.WriteString(`<blockquote class="msg-quote">`)
		for i, line := range lines[:quoted] {
			if i > 0 {
				b.WriteString("<br>")
			}
			content, _ := quoteLine(line)
			b.WriteString(html.EscapeString(content))
		}
		b.WriteString("</blockquote>")
		// The composer leaves one empty line between the quote and the reply.
		if quoted < len(lines) && lines[quoted] == "" {
			quoted++
		}
	}

	for i := quoted; i < len(lines); i++ {
		if i > quoted {
			b.WriteString("<br>")
		}
		b.WriteString(html.EscapeString(lines[i]))
	}

	return template.HTML(b.String()) //nolint:gosec // every line is escaped
}
