package ghost

import "net/http"

func handleSend(w http.ResponseWriter, r *http.Request) {
	target := r.FormValue("targetID")
	text := r.FormValue("msgText")
	res := SendMessage(target, text)
	w.Write([]byte(res))
}
