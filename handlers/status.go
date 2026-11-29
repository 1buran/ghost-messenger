package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/htmlpart"
)

// writeStatus writes a status line for an htmx target. State is "pending",
// "ok" or "error".
func writeStatus(w http.ResponseWriter, status int, text, state string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(htmlpart.Status(text, state))
}
