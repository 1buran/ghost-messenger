package handlers

import (
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/identity"
)

func Alias(ident *identity.Service, validate func(string) error) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		// todo: replace space duplicates with regex [ ]{2,} -> ' '
		alias := strings.TrimSpace(r.FormValue("myAlias"))
		if err := validate(alias); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		ident.SetAlias(alias)
		ident.BroadcastAlias()

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Name is changed, contacts notified"))
	}
}
