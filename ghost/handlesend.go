package ghost

import (
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/sse"
)

func handleSend(w http.ResponseWriter, r *http.Request) {
	safeText := strings.ReplaceAll(html.EscapeString(r.FormValue("msgText")), "\n", "<br>")
	if ok := SendText(r.FormValue("msgText"), r.FormValue("targetID")); ok {
		sse.NotifyAboutSend(fmt.Sprintf("[%s]: %s", MyAlias, safeText))
	}
}
