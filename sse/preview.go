package sse

import (
	"html"
	"strings"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
)

// previewLimit is how many runes of a message a notification shows before it is
// cut. A notification body is a couple of lines on a phone; the whole message is
// in the app.
const previewLimit = 160

// previewPolicy drops every tag: a preview is plain text, not markup.
var previewPolicy = bluemonday.StrictPolicy()

// previewText flattens a message body into a single plain-text line for the
// notification shade: markup is dropped, HTML entities are decoded, runs of
// whitespace collapse into single spaces, and the result is cut at previewLimit
// runes. It is applied to both the escaped body of a TEXT message and the
// sanitized body of an HTML one, so the app never sees either form.
func previewText(text string) string {
	plain := previewPolicy.Sanitize(text)
	plain = html.UnescapeString(plain)
	plain = strings.Join(strings.Fields(plain), " ")

	if utf8.RuneCountInString(plain) > previewLimit {
		plain = strings.TrimSpace(string([]rune(plain)[:previewLimit])) + "…"
	}
	return plain
}
