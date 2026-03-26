package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/contacts"
)

func Send(roster *contacts.Service, im *chat.Service) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		text := r.FormValue("msgText")
		target := r.FormValue("targetID")
		go im.SendText(text, roster.PeerID(target))
		w.WriteHeader(http.StatusNoContent)
	}
}
