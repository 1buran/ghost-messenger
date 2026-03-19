package ghost

import (
	"embed"
	_ "embed"
	"html/template"
	"net/http"
)

//go:embed templates/*.html
var templateFS embed.FS

var ui *template.Template

func init() {
	ui = template.Must(template.ParseFS(templateFS, "templates/*.html"))
}

func handleRoot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := ui.ExecuteTemplate(w, "layout", struct {
		PeerID, MyAlias string
	}{PeerID: MyPeerID, MyAlias: MyAlias}); err != nil {
		w.Write([]byte("template error: " + err.Error()))
	}
}
