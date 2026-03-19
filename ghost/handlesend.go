package ghost

import (
	"fmt"
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/sse"
)

func handleSend(w http.ResponseWriter, r *http.Request) {
	msgText := r.FormValue("msgText")
	if ok := SendText(msgText, r.FormValue("targetID")); ok {
		sse.NotifyAboutSend(fmt.Sprintf("[%s]: %s", MyAlias, msgText))
	}
}
