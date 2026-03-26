package handlers

import (
	"io"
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

func SendImage(roster *contacts.Service, im *chat.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			return
		}

		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		defer file.Close()

		bytes, err := io.ReadAll(file)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		target := r.FormValue("targetID")
		caption := r.FormValue("caption")

		go im.SendImage(bytes, roster.PeerID(target), caption)
		w.WriteHeader(http.StatusNoContent)
	}
}
