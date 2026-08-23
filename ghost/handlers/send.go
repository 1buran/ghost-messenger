package handlers

import (
	"io"
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/core"
	"github.com/1buran/ghost-messenger/ghost/messages"
	"github.com/1buran/ghost-messenger/ghost/types"
)

// Send forwards a text message into the dispatcher; the messages.Outbox
// model performs the actual delivery.
func Send(dispatch *core.Dispatcher) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		// todo: check r.Method (GET currently mutates state) and validate
		// targetID: empty/unknown IDs still spawn a send attempt.
		text := r.FormValue("msgText")
		to := r.FormValue("targetID")
		dispatch.Send(messages.OutgoingText{To: types.GhostID(to), Text: text})
		w.WriteHeader(http.StatusNoContent)
	}
}

// SendImage forwards an image message into the dispatcher; the
// messages.Outbox model performs the actual delivery.
func SendImage(dispatch *core.Dispatcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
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
		to := r.FormValue("targetID")
		caption := r.FormValue("caption")

		dispatch.Send(messages.OutgoingImage{To: types.GhostID(to), Data: bytes, Title: caption})
		w.WriteHeader(http.StatusNoContent)
	}
}
