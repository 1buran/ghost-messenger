package ghost

import (
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/contacts"
)

func handleAlias(roster *contacts.Service, validate func(string) error) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		alias := strings.TrimSpace(r.FormValue("myAlias")) // todo: replace space duplicates with regex [ ]{2,} -> ' '
		if err := validate(alias); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		BroadcastMeet(roster, alias)

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Name is changed, contacts notified"))
	}
}
