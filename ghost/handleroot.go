package ghost

import (
	"embed"
	_ "embed"
	"html/template"
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/contacts"
)

//go:embed templates/*.html
var templateFS embed.FS

var ui *template.Template

func init() {
	ui = template.Must(template.ParseFS(templateFS, "templates/*.html"))
}

func handleRoot(roster *contacts.Service) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := ui.ExecuteTemplate(w, "layout", struct {
			PeerID, Meet string
		}{PeerID: MyPeerID, Meet: roster.Meet()}); err != nil {
			w.Write([]byte("template error: " + err.Error()))
		}
	}
}
