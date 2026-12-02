package handlers

import (
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/types"
)

// ContactAdder is the roster side of importing a contact from an invite.
type ContactAdder interface {
	Add(id types.GhostID, node types.PeerID, bot bool) error
	Alias(id types.GhostID) string
	ID(id types.PeerID) types.GhostID
	PinAccount(id types.GhostID, pub []byte) error
	Saved(id types.GhostID) bool
	SetAlias(id types.GhostID, alias string)
}

// ContactRemover is the roster side of deleting a contact.
type ContactRemover interface {
	Bot(id types.GhostID) bool
	Delete(id types.GhostID) error
}

// RmbotStager queues a contact whose removal waits for the peer to confirm.
type RmbotStager interface {
	Stage(id types.GhostID) error
}

// RemoveContact deletes a contact from the roster by its Ghost ID. A bot is
// staged for the bot sweeper: the client keeps asking it to stop until the
// bot confirms with UNSUBSCRIBE, and only then deletes its stored data. A plain
// contact goes at once. Staging and the repeated send do not depend on the
// network, so the request succeeds offline too.
func RemoveContact(roster ContactRemover, rmbot RmbotStager, dispatcher *core.Dispatcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		id := types.GhostID(r.URL.Query().Get("id"))
		if id == "" {
			http.Error(w, "contact id is required", http.StatusBadRequest)
			return
		}

		if roster.Bot(id) {
			if err := rmbot.Stage(id); err != nil {
				http.Error(w, "failed to remove the contact", http.StatusInternalServerError)
				return
			}
			dispatcher.Dispatch(sweeper.Sweep{})
			w.Header().Set("HX-Trigger", "contactsChanged")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		// todo: tell the peer that the dialog is over (EXIT_DIRECT) before
		// deleting a plain contact. A receiver would drop the contact and
		// refresh the roster, which needs a protocol type and an SSE event.
		if err := roster.Delete(id); err != nil {
			http.Error(w, "failed to remove the contact", http.StatusInternalServerError)
			return
		}
		w.Header().Set("HX-Trigger", "contactsChanged")
		w.WriteHeader(http.StatusNoContent)
	}
}

// AddContact accepts an invite link or a bare peer ID and stores the peer in
// the contacts, optionally with the name carried by the link. A new contact is
// asked to meet: the invitation adds the contact locally, and the MEET lets the
// peer accept it on its side.
func AddContact(roster ContactAdder, meet MeetRequester, own types.GhostID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil {
			writeStatus(w, http.StatusBadRequest, "failed to read the invite", "error")
			return
		}

		invite, err := identity.ParseInviteLink(r.FormValue("link"))
		if err != nil {
			writeStatus(w, http.StatusBadRequest, err.Error(), "error")
			return
		}

		id := invite.AccountID
		if invite.Version == 1 {
			id = roster.ID(invite.Node)
		}
		if id == own {
			writeStatus(w, http.StatusBadRequest, "this is your own ghost id", "error")
			return
		}

		alias := strings.TrimSpace(domain.Policy.Sanitize(invite.Alias))
		if alias != "" && domain.ValidateAlias(alias) != nil {
			alias = ""
		}

		if roster.Saved(id) {
			// An existing custom name wins; the placeholder can be replaced by
			// the name the invite carries.
			if alias != "" && roster.Alias(id) == "ghost-"+string(id) {
				roster.SetAlias(id, alias)
			}
			w.Header().Set("HX-Trigger", "contactsChanged")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(htmlpart.RosterNotice("Contact added"))
			return
		}

		if invite.Version == 2 {
			if err := roster.PinAccount(id, invite.AccountPub); err != nil {
				writeStatus(w, http.StatusInternalServerError, "failed to pin the account key", "error")
				return
			}
		}
		if err := roster.Add(id, invite.Node, false); err != nil {
			writeStatus(w, http.StatusInternalServerError, "failed to add the contact", "error")
			return
		}
		if alias != "" {
			roster.SetAlias(id, alias)
		}
		if err := meet.Request(invite.Node); err != nil {
			writeStatus(w, http.StatusInternalServerError, "failed to send the meet request", "error")
			return
		}

		w.Header().Set("HX-Trigger", "contactsChanged")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(htmlpart.RosterNotice("Contact added"))
	}
}
