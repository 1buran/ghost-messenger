package sse

import "github.com/microcosm-cc/bluemonday"

var Policy = bluemonday.UGCPolicy()

func init() {
	Policy.AllowElements("div", "span", "a", "h1", "h2", "h3", "img", "svg", "path", "i")
	Policy.AllowLists()
	Policy.AllowImages()
	Policy.AllowStyling()
	Policy.AllowTables()
	Policy.AllowDataAttributes()
	Policy.AllowStandardURLs()
	Policy.AllowURLSchemes("magnet")
	Policy.AllowAttrs("class").OnElements("div", "span", "a", "img")
	Policy.AllowAttrs("href", "target", "rel").OnElements("a")
}

func Sanitize(s string) string {
	return Policy.Sanitize(s)
}
