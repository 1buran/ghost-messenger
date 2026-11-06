package handlers

import (
	"html/template"
	"net/http"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
)

// PendingMeetSource exposes the first pending incoming meet request.
type PendingMeetSource interface {
	NextIncoming() (id types.GhostID, alias string, ok bool)
}

// Root renders the client. The alias is read on every request: it changes at
// runtime, and a value captured when the node started would keep the old name
// in the name field and on the settings screen. A pending meet request is
// rendered with the page too, so a request stored before a restart is shown
// again instead of waiting for the next MEET.
func Root(myPeerID types.GhostID, alias AliasSource, meet PendingMeetSource) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		data := struct {
			PeerID  types.GhostID
			Meet    string
			Pending template.HTML
		}{PeerID: myPeerID, Meet: alias.Alias(myPeerID)}

		if id, alias, ok := meet.NextIncoming(); ok {
			// htmlpart.MeetRequest escapes the alias with html/template.
			data.Pending = template.HTML(htmlpart.MeetRequest(id, alias)) //nolint:gosec // escaped by htmlpart
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := templates.UI.ExecuteTemplate(w, "layout", data); err != nil {
			_, _ = w.Write([]byte("template error: " + err.Error()))
		}
	}
}
