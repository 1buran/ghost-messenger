package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/htmlpart"
	"github.com/1buran/ghost-messenger/ghost/identity"

	"github.com/microcosm-cc/bluemonday"
)

var Policy = bluemonday.StrictPolicy()

func Alias(ident *identity.Service, validate func(string) error) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		alias := Policy.Sanitize(
			htmlpart.ForceOneLine.ReplaceAllString(r.FormValue("myAlias"), ""))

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
