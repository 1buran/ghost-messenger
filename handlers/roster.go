package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/types"
	"github.com/1buran/ghost-messenger/ui"
)

// PeerSource reports the peers and the bots that are connected right now.
type PeerSource interface {
	ConnectedPeers() (peers, bots []types.PeerID)
}

// Roster serves the contact list as HTML. This is what a client asks for when it
// has just connected: the stream carries the roster updates, not the state, so a
// client that arrives after the last change would otherwise render an empty
// list. The Android WebView arrives that way after every swipe of the task — the
// node survives in the service while the page is built from scratch.
func Roster(roster *contacts.Service, peers PeerSource, ignore types.GhostID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		connected, bots := peers.ConnectedPeers()

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(ui.RosterHTML(roster, connected, bots, ignore))
	}
}
