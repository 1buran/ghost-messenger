package handlers

import (
	"context"
	"net/http"
	"strings"
)

// PairingStarter validates and starts a pairing attempt from the master.
type PairingStarter interface {
	ValidateLink(link string) error
	Pair(ctx context.Context, link string) error
}

// PairDevice accepts the one-time link shown by a new device and starts the
// asynchronous pairing exchange.
func PairDevice(starter PairingStarter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			writeStatus(w, http.StatusBadRequest, "Invalid pairing request.", "error")
			return
		}

		link := strings.TrimSpace(r.FormValue("link"))
		if link == "" {
			writeStatus(w, http.StatusBadRequest, "Paste a pairing link.", "error")
			return
		}
		if err := starter.ValidateLink(link); err != nil {
			writeStatus(w, http.StatusBadRequest, err.Error(), "error")
			return
		}
		if err := starter.Pair(r.Context(), link); err != nil {
			writeStatus(w, http.StatusInternalServerError, "Failed to start pairing.", "error")
			return
		}

		writeStatus(w, http.StatusOK, "Request sent. Waiting for the device...", "pending")
	}
}
