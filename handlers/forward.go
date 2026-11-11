package handlers

import (
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

const (
	maxForwardMessages = 20
	maxForwardTargets  = 20
)

// Forward accepts the messages a client has selected and the contacts to send
// them to. The bodies are loaded inside the outbox effect, so the handler only
// validates the IDs and dispatches the request.
func Forward(dispatcher *core.Dispatcher, contacts contactStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		ids := uniqueIDs(r.Form["messageID"], maxForwardMessages)
		targets := uniqueTargets(r.Form["targetID"], maxForwardTargets)
		if len(ids) == 0 || len(targets) == 0 {
			http.Error(w, "no messages or recipients selected", http.StatusBadRequest)
			return
		}
		for _, target := range targets {
			if !contacts.Saved(target) {
				http.Error(w, "unknown contact", http.StatusBadRequest)
				return
			}
		}

		dispatcher.Dispatch(messages.OutgoingForward{IDs: ids, To: targets})
		w.WriteHeader(http.StatusNoContent)
	}
}

func uniqueIDs(values []string, limit int) []string {
	seen := make(map[string]struct{}, len(values))
	ids := make([]string, 0, min(len(values), limit))
	for _, value := range values {
		if len(ids) == limit {
			break
		}
		value = strings.TrimSpace(value)
		if !domain.IsUUID(value) {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		ids = append(ids, value)
	}
	return ids
}

func uniqueTargets(values []string, limit int) []types.GhostID {
	seen := make(map[types.GhostID]struct{}, len(values))
	targets := make([]types.GhostID, 0, min(len(values), limit))
	for _, value := range values {
		if len(targets) == limit {
			break
		}
		id := types.GhostID(strings.TrimSpace(value))
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		targets = append(targets, id)
	}
	return targets
}
