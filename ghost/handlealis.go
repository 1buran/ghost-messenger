package ghost

import (
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/storage"
)

func handleAlias(store *storage.Storage) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		BroadcastMeet(store, r.FormValue("myAlias"))
	}
}
