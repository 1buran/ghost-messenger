package handlers

import (
	"io"
	"net/http"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// contactStore reports whether a Ghost ID belongs to a saved contact.
type contactStore interface {
	Saved(id types.GhostID) bool
}

// Send forwards a text message into the dispatcher; the messages.Outbox
// model performs the actual delivery.
func Send(dispatcher *core.Dispatcher, contacts contactStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		to := types.GhostID(r.FormValue("targetID"))
		if !contacts.Saved(to) {
			http.Error(w, "unknown contact", http.StatusBadRequest)
			return
		}

		dispatcher.Dispatch(messages.OutgoingText{To: to, Text: r.FormValue("msgText")})
		w.WriteHeader(http.StatusNoContent)
	}
}

// SendImage forwards an image message into the dispatcher; the
// messages.Outbox model performs the actual delivery.
func SendImage(dispatcher *core.Dispatcher, contacts contactStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		to := types.GhostID(r.FormValue("targetID"))
		if !contacts.Saved(to) {
			http.Error(w, "unknown contact", http.StatusBadRequest)
			return
		}

		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer func() { _ = file.Close() }()

		bytes, err := io.ReadAll(file)
		// todo: io.ReadAll loads the whole image into memory with no size cap;
		// use http.MaxBytesReader (e.g. 8 MiB) to prevent OOM from a huge upload.
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		caption := r.FormValue("caption")

		dispatcher.Dispatch(messages.OutgoingImage{To: to, Data: bytes, Title: caption})
		w.WriteHeader(http.StatusNoContent)
	}
}
