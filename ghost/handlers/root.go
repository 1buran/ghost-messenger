package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/templates"
)

func Root(myPeerID, myAlias string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := templates.UI.ExecuteTemplate(w, "layout", struct {
			PeerID, Meet string
		}{PeerID: myPeerID, Meet: myAlias}); err != nil {
			w.Write([]byte("template error: " + err.Error()))
		}
	}
}
