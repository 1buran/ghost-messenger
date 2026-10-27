package handlers

import (
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

// ContactAdder is the roster side of importing a contact from an invite.
type ContactAdder interface {
	Add(id types.PeerID, bot bool) error
	Alias(id types.GhostID) string
	ID(id types.PeerID) types.GhostID
	Saved(id types.GhostID) bool
	SetAlias(id types.GhostID, alias string)
}

// AddContact accepts an invite link or a bare peer ID and stores the peer in
// the roster, optionally with the name carried by the link.
func AddContact(roster ContactAdder, own types.GhostID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "failed to read the invite", http.StatusBadRequest)
			return
		}

		peer, alias, err := identity.ParseInvite(r.FormValue("link"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		id := roster.ID(peer)
		if id == own {
			http.Error(w, "this is your own ghost id", http.StatusBadRequest)
			return
		}

		alias = strings.TrimSpace(Policy.Sanitize(alias))
		if alias != "" && domain.ValidateAlias(alias) != nil {
			alias = ""
		}

		if roster.Saved(id) {
			// An existing custom name wins; the placeholder can be replaced by
			// the name the invite carries.
			if alias != "" && roster.Alias(id) == "ghost-"+string(id) {
				roster.SetAlias(id, alias)
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if err := roster.Add(peer, false); err != nil {
			http.Error(w, "failed to add the contact", http.StatusInternalServerError)
			return
		}
		if alias != "" {
			roster.SetAlias(id, alias)
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
