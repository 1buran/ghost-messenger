package ghost

import (
	"fmt"
	"net/http"
)

func handleSend(w http.ResponseWriter, r *http.Request) {
	msgText := r.FormValue("msgText")
	if ok := SendText(msgText, r.FormValue("targetID")); ok {
		NotifyAboutSend(fmt.Sprintf("[%s]: %s", MyAlias, msgText))
	}
}
