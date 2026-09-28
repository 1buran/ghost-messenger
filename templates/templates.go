package templates

import (
	"embed"
	"html/template"
)

//go:embed *.html
var fs embed.FS

var UI *template.Template

func init() {
	UI = template.Must(template.ParseFS(fs, "*.html"))
}
