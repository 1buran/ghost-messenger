package ghost

import (
	"fmt"
	"net/http"
)

func handleSend(w http.ResponseWriter, r *http.Request) {
	msgText := r.FormValue("msgText")
	NotifyAboutSend(fmt.Sprintf("[%s]: %s", MyAlias, msgText))
	res := SendText(msgText, r.FormValue("targetID"))
	w.Write([]byte(res))
}
