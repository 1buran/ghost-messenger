package ghost

import (
	"html"
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/sse"
)

func handleSend(roster *contacts.Service) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		safeText := strings.ReplaceAll(html.EscapeString(r.FormValue("msgText")), "\n", "<br>")
		if msgID := SendText(
			r.FormValue("msgText"), roster.PeerID(r.FormValue("targetID"))); msgID != "" {
			sse.NotifyAboutSend(msgID, roster.Meet(), safeText)
		}
	}
}
