package htmlpart

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"path/filepath"
	"regexp"
	"sync"
)

//go:embed parts/*.html
var partsFS embed.FS

var Parts *template.Template

func init() {
	Parts = template.Must(LoadParts())
}

var (
	removeSpaceDuplicates        = regexp.MustCompile(`\s{2,}`)
	removeExtraSpacesBetweenTags = regexp.MustCompile(`>\s*<`)
)

func ForceOneLine(b []byte) []byte {
	return removeExtraSpacesBetweenTags.ReplaceAll(
		removeSpaceDuplicates.ReplaceAll(
			bytes.ReplaceAll(b, []byte("\n"), []byte("")), []byte(" ")), []byte("><"))
}

func LoadParts() (parts *template.Template, err error) {
	parts = template.New("")

	err = fs.WalkDir(partsFS, "parts", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}

		b, err := partsFS.ReadFile(path)
		if err != nil {
			return err
		}

		oneline := ForceOneLine(b)

		name := filepath.Base(path)
		_, err = parts.New(name).Parse(string(oneline))
		return err
	})

	return
}

var buffers = sync.Pool{
	New: func() any {
		b := new(bytes.Buffer)
		b.Grow(1024)
		return b
	},
}

func renderTemplate(name string, data any) []byte {
	buf := buffers.Get().(*bytes.Buffer)
	defer buffers.Put(buf)

	buf.Reset()
	if err := Parts.ExecuteTemplate(buf, name, data); err != nil {
		return nil
	}

	// make copy to prevent mess of data cos we used sync.Pool
	res := make([]byte, buf.Len())
	copy(res, buf.Bytes())
	return res
}

func ContactBot(id, alias string, spec []byte, online bool) []byte {
	return renderTemplate("roster-bot.html",
		map[string]any{"ID": id, "Alias": alias, "Online": online, "Spec": string(spec)})
}

func ContactUser(id, alias string, online bool) []byte {
	return renderTemplate("roster-user.html",
		map[string]any{"ID": id, "Alias": alias, "Online": online})
}

func MessageTo(id, ts, to, peer string, text any) []byte {
	return renderTemplate("msg-to.html",
		map[string]any{"ID": id, "Ts": ts, "Name": to, "Text": text, "PeerID": peer})
}

func MessageFrom(ts, from, peer string, text any) []byte {
	return renderTemplate("msg-from.html",
		map[string]any{"Ts": ts, "Name": from, "Text": text, "PeerID": peer})
}

func MessageAlert(ts, text string) []byte {
	return renderTemplate("msg-sys.html",
		map[string]any{"Type": "alert", "Ts": ts, "Text": text})
}

func MessageInfo(ts, text string) []byte {
	return renderTemplate("msg-sys.html",
		map[string]any{"Type": "info", "Ts": ts, "Text": text})
}

func MessageMeet(ts, text string) []byte {
	return renderTemplate("msg-chat.html",
		map[string]any{"Type": "meet", "Ts": ts, "Text": text})
}

func MessageSubscribe(ts, text string) []byte {
	return renderTemplate("msg-chat.html",
		map[string]any{"Type": "subscribe", "Ts": ts, "Text": text})
}

func MessageUnsubscribe(ts, text string) []byte {
	return renderTemplate("msg-chat.html",
		map[string]any{"Type": "unsubscribe", "Ts": ts, "Text": text})
}

func MessageImageFrom(ts, from, peer, bs64, title string) []byte {
	return renderTemplate("img-from.html",
		map[string]any{"Ts": ts, "Name": from, "Bs64": bs64, "PeerID": peer})
}

func MessageImageTo(id, ts, to, peer, bs64, title string) []byte {
	return renderTemplate("img-to.html",
		map[string]any{"ID": id, "Ts": ts, "Name": to, "Bs64": bs64, "PeerID": peer})
}

func MessageTech(ts, text string) []byte {
	return renderTemplate("msg-log.html",
		map[string]any{"Type": "tech", "Ts": ts, "Text": text})
}

func MessageError(ts, text string) []byte {
	return renderTemplate("msg-log.html",
		map[string]any{"Type": "error", "Ts": ts, "Text": text})
}
