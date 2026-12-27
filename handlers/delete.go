package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// Delete accepts a message the user wants to remove. The domain queues a DELETE
// for the peer unless the message never left the outgoing queue.
func Delete(dispatcher *core.Dispatcher, contacts contactStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		messageID := r.FormValue("messageID")
		peer := types.GhostID(r.FormValue("targetID"))
		if !domain.IsUUID(messageID) || peer == "" {
			http.Error(w, "invalid message", http.StatusBadRequest)
			return
		}
		if !contacts.Saved(peer) {
			http.Error(w, "unknown contact", http.StatusBadRequest)
			return
		}

		dispatcher.Dispatch(messages.OutgoingDelete{To: peer, MsgID: messageID})
		w.WriteHeader(http.StatusNoContent)
	}
}
