package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/ui"
)

// RosterRenderer renders the initial roster fragment.
type RosterRenderer interface {
	Render() []byte
}

// ContactsRenderer renders only the CONTACTS rows for a pointwise refresh.
type ContactsRenderer interface {
	Contacts() []byte
}

// Roster serves the contact list as HTML. This is what a client asks for when it
// has just connected: the stream carries the roster updates, not the state, so a
// client that arrives after the last change would otherwise render an empty
// list. The Android WebView arrives that way after every swipe of the task — the
// node survives in the service while the page is built from scratch.
func Roster(renderer RosterRenderer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(renderer.Render())
	}
}

// Contacts serves only the CONTACTS rows and asks the nearby model to re-filter
// its last scan. It runs on every contactsChanged, so a peer that has just
// become a contact leaves NEARBY without waiting for the next discovery scan.
func Contacts(renderer ContactsRenderer, dispatcher *core.Dispatcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(renderer.Contacts())
		dispatcher.Dispatch(ui.NearbyInvalidate{})
	}
}
