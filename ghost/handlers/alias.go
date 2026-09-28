package handlers

import (
	"net/http"

	"github.com/microcosm-cc/bluemonday"

	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/identity"
)

var Policy = bluemonday.StrictPolicy()

func Alias(ident *identity.Service, validate func(string) error) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		b := Policy.SanitizeBytes(
			htmlpart.ForceOneLine([]byte(r.FormValue("myAlias"))))

		alias := string(b)

		if err := validate(alias); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		ident.SetAlias(alias)
		ident.BroadcastAlias()

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Name is changed, contacts notified"))
	}
}
