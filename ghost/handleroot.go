package ghost

import (
	_ "embed"
	"html/template"
	"net/http"
)

//go:embed templates/index.html
var indexHTML string

var indexPage *template.Template

func init() {
	indexPage = template.Must(template.New("index.html").Parse(indexHTML))
}

func handleRoot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := indexPage.Execute(w, struct {
		PeerID string
	}{PeerID: peerID}); err != nil {
		w.Write([]byte("template error: " + err.Error()))
	}
}
