package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
)

// Root renders the client. The alias is read on every request: it changes at
// runtime, and a value captured when the node started would keep the old name
// in the name field and on the settings screen.
func Root(myPeerID types.GhostID, alias AliasSource) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := templates.UI.ExecuteTemplate(w, "layout", struct {
			PeerID types.GhostID
			Meet   string
		}{PeerID: myPeerID, Meet: alias.Alias(myPeerID)}); err != nil {
			_, _ = w.Write([]byte("template error: " + err.Error()))
		}
	}
}
