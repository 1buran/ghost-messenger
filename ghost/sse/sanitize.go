package sse

import "github.com/microcosm-cc/bluemonday"

var Policy = bluemonday.UGCPolicy()

func init() {
	Policy.AllowLists()
	Policy.AllowImages()
	Policy.AllowStyling()
	Policy.AllowTables()
	Policy.AllowStandardURLs()
	Policy.AllowElements("div", "span", "a")
	Policy.AllowAttrs("class").OnElements("div", "span", "a")
	Policy.AllowAttrs("href", "target", "rel").OnElements("a")
}

func Sanitize(s string) string {
	return Policy.Sanitize(s)
}
