package sse

import (
	"regexp"

	"github.com/microcosm-cc/bluemonday"
)

var (
	// Policy is the sanitizer of HTML messages received from peers.
	Policy = bluemonday.UGCPolicy()

	botButtonType = regexp.MustCompile(`^button$`)

	// botButtonCommand matches a slash command with single-space-separated
	// arguments: \S keeps whitespace and newlines out of every word.
	botButtonCommand = regexp.MustCompile(`^/\S+(?: \S+)*$`)
)

func init() {
	Policy.AllowElements("div", "span", "a", "h1", "h2", "h3", "img", "svg", "path", "i", "button")
	Policy.AllowLists()
	Policy.AllowImages()
	Policy.AllowStyling()
	Policy.AllowTables()
	Policy.AllowDataAttributes()
	Policy.AllowStandardURLs()
	Policy.AllowURLSchemes("magnet")
	// todo: drop links to loopback hosts from message bodies. A peer has no reason
	// to point at this machine, and the web client would send the browser there,
	// hitting whatever listens on the user's own loopback. The hook is
	// Policy.AllowURLSchemeWithCustomPolicy("http", func(u *url.URL) bool), and the
	// same for "https": AllowStandardURLs leaves those schemes with an empty policy
	// list, an appended policy becomes the only judge for them, and a relative URL
	// (u.Scheme == "") is a separate branch that stays allowed. Judge the parsed
	// address, not the string — 127.1, 2130706433 and [::1] are the same host as
	// 127.0.0.1 — and cover it with a test. The Android app already refuses to load
	// any page but its own node, so this layer is for the browser.
	Policy.AllowAttrs("class").OnElements("div", "span", "a", "img")
	Policy.AllowAttrs("href", "target", "rel").OnElements("a")
	// Bot HTML buttons: a click sends the value as a typed bot command. The
	// class is carried by the global style policy; the client only reacts to
	// .bot-button with a valid slash command in value, and event handlers or
	// any other attributes are stripped.
	Policy.AllowAttrs("type").Matching(botButtonType).OnElements("button")
	Policy.AllowAttrs("value").Matching(botButtonCommand).OnElements("button")
}

func Sanitize(s string) string {
	return Policy.Sanitize(s)
}
