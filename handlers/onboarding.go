package handlers

import (
	"bytes"
	"net/http"

	"github.com/skip2/go-qrcode"

	"github.com/1buran/ghost-messenger/templates"
)

// OnboardingSource exposes the first-launch state to the root page.
type OnboardingSource interface {
	Active() bool
	Link() string
}

// OnboardingCreator completes onboarding with the temporary local account.
type OnboardingCreator interface {
	CreateAccount() error
}

// OnboardingJoiner starts a join attempt and returns its link.
type OnboardingJoiner interface {
	StartJoin() (string, error)
}

// CreateAccount keeps the local self-signed account and reloads the full app.
func CreateAccount(creator OnboardingCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := creator.CreateAccount(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Land on the roster: the first thing the new account needs is a name.
		// A same-page hash redirect does not reload the document, so ask htmx
		// to refresh it and drop the server-rendered onboarding overlay.
		w.Header().Set("HX-Refresh", "true")
		w.Header().Set("HX-Redirect", "/#roster")
		w.WriteHeader(http.StatusOK)
	}
}

// JoinAccount starts a pairing join and renders the QR/link panel.
func JoinAccount(joiner OnboardingJoiner) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		link, err := joiner.StartJoin()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		var buf bytes.Buffer
		if err := templates.UI.ExecuteTemplate(&buf, "onboarding-join", struct {
			JoinLink string
		}{JoinLink: link}); err != nil {
			http.Error(w, "failed to render the pairing link", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	}
}

// OnboardingQR returns the QR code of the current onboarding join link.
func OnboardingQR(source OnboardingSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		link := source.Link()
		if link == "" {
			http.NotFound(w, r)
			return
		}
		// A negative size makes every QR module an integer number of pixels;
		// the CSS scales the whole image down, so module edges stay sharp.
		png, err := qrcode.Encode(link, qrcode.Medium, -10)
		if err != nil {
			http.Error(w, "failed to build the qr code", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(png)
	}
}
