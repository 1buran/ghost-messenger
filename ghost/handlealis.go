package ghost

import "net/http"

func handleAlias(w http.ResponseWriter, r *http.Request) {
	BroadcastMeet(r.FormValue("myAlias"))
}
