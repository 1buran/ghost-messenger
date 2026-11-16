package handlers

import (
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// Edit accepts a replacement text for a message the user sent. The domain
// replaces the stored payload and queues an EDIT for the peer.
func Edit(dispatcher *core.Dispatcher, contacts contactStore) http.HandlerFunc {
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
		text := r.FormValue("msgText")
		if !domain.IsUUID(messageID) || peer == "" || strings.TrimSpace(text) == "" {
			http.Error(w, "invalid message", http.StatusBadRequest)
			return
		}
		if !contacts.Saved(peer) {
			http.Error(w, "unknown contact", http.StatusBadRequest)
			return
		}

		dispatcher.Dispatch(messages.OutgoingEdit{
			To:    peer,
			MsgID: messageID,
			Payload: &protocol.GhostMessage{
				Type: protocol.GhostMessage_TEXT,
				Text: text,
			},
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
