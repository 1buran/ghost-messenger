package handlers

import (
	"errors"
	"net/http"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/handshake"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/types"
	"github.com/1buran/ghost-messenger/ui"
)

const (
	// meetsChanged tells the browser that the contacts and the pending meet
	// queue have changed and both views should refresh.
	meetsChanged = "contactsChanged, pendingMeetsChanged"
	// pendingMeetsChanged refreshes only the pending queue.
	pendingMeetsChanged = "pendingMeetsChanged"
)

// MeetRequester asks a network peer to meet.
type MeetRequester interface {
	Request(node types.PeerID) error
}

// MeetAnswerer answers an incoming meet request and exposes the next one.
type MeetAnswerer interface {
	AcceptIncoming(id types.GhostID) error
	DeclineIncoming(id types.GhostID) error
	NextIncoming() (id types.GhostID, alias string, ok bool)
}

// RequestMeet sends a MEET to a nearby peer from the list.
func RequestMeet(meet MeetRequester, dispatcher *core.Dispatcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "failed to read the request", http.StatusBadRequest)
			return
		}

		node := types.PeerID(r.FormValue("node"))
		if node == "" {
			http.Error(w, "peer id is required", http.StatusBadRequest)
			return
		}
		if _, err := node.Decode(); err != nil {
			http.Error(w, "invalid peer id", http.StatusBadRequest)
			return
		}

		if err := meet.Request(node); err != nil {
			http.Error(w, "failed to send the meet request", http.StatusInternalServerError)
			return
		}
		dispatcher.Dispatch(ui.NearbyInvalidate{})

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(htmlpart.RosterNotice(
			"Meet request sent. You will be notified when the contact accepts."))
	}
}

// AcceptMeet saves the peer outside contacts whose request waits for the user and sends
// a MEET back. When another request is still pending, the answer carries the
// next prompt; otherwise it is empty with 200.
func AcceptMeet(meet MeetAnswerer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := meetAnswerID(w, r)
		if !ok {
			return
		}

		err := meet.AcceptIncoming(id)
		switch {
		case errors.Is(err, handshake.ErrNoMeetRequest):
			http.Error(w, "no pending meet request", http.StatusNotFound)
		case err != nil:
			http.Error(w, "failed to accept the meet request", http.StatusInternalServerError)
		default:
			w.Header().Set("HX-Trigger", meetsChanged)
			nextMeet(w, meet)
		}
	}
}

// DeclineMeet drops the incoming meet request without saving the peer.
func DeclineMeet(meet MeetAnswerer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := meetAnswerID(w, r)
		if !ok {
			return
		}

		if err := meet.DeclineIncoming(id); err != nil {
			http.Error(w, "failed to decline the meet request", http.StatusInternalServerError)
			return
		}
		w.Header().Set("HX-Trigger", pendingMeetsChanged)
		nextMeet(w, meet)
	}
}

// nextMeet writes the next pending prompt, or an empty 200 when the queue is
// drained. The client swaps the answer into the prompt container.
func nextMeet(w http.ResponseWriter, meet MeetAnswerer) {
	id, alias, ok := meet.NextIncoming()
	if !ok {
		w.WriteHeader(http.StatusOK)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(htmlpart.MeetRequest(id, alias))
}

// meetAnswerID reads the request form shared by accept and decline.
func meetAnswerID(w http.ResponseWriter, r *http.Request) (types.GhostID, bool) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return "", false
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "failed to read the request", http.StatusBadRequest)
		return "", false
	}

	id := types.GhostID(r.FormValue("id"))
	if id == "" {
		http.Error(w, "contact id is required", http.StatusBadRequest)
		return "", false
	}
	return id, true
}
