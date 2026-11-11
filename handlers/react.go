package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// React accepts a reaction code for the message a client clicked. The code is
// validated against the fixed palette here, so an arbitrary string never
// reaches the wire.
func React(dispatcher *core.Dispatcher, contacts contactStore) http.HandlerFunc {
	return reactHandler(dispatcher, contacts, false)
}

// ReactToggle sets the reaction code, or removes it when the user already has
// that reaction on the message.
func ReactToggle(dispatcher *core.Dispatcher, contacts contactStore) http.HandlerFunc {
	return reactHandler(dispatcher, contacts, true)
}

func reactHandler(dispatcher *core.Dispatcher, contacts contactStore, toggle bool) http.HandlerFunc {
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
		code := r.FormValue("code")
		if !domain.IsUUID(messageID) || peer == "" || !domain.IsReactionCode(code) {
			http.Error(w, "invalid reaction", http.StatusBadRequest)
			return
		}
		if !contacts.Saved(peer) {
			http.Error(w, "unknown contact", http.StatusBadRequest)
			return
		}

		dispatcher.Dispatch(messages.OutgoingReaction{To: peer, MsgID: messageID, Code: code, Toggle: toggle})
		w.WriteHeader(http.StatusNoContent)
	}
}
