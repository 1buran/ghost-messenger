package ghost

import (
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/contacts"
)

func handleAlias(roster *contacts.Service, validate func(string) error) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		alias := r.FormValue("myAlias")
		if err := validate(alias); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		BroadcastMeet(roster, alias)

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Name is changed, contacts notified"))
	}
}
