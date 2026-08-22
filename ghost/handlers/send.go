package handlers

import (
	"io"
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/types"
)

func Send(im *chat.Service) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		// todo: check r.Method (GET currently mutates state) and validate
		// targetID: empty/unknown IDs still spawn a send attempt.
		text := r.FormValue("msgText")
		to := r.FormValue("targetID")
		// not wait, the result will come back through SSE
		go func() { _, _ = im.SendText(text, types.GhostID(to)) }()
		w.WriteHeader(http.StatusNoContent)
	}
}

func SendImage(im *chat.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			return
		}

		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer func() { _ = file.Close() }()

		bytes, err := io.ReadAll(file)
		// todo: io.ReadAll loads the whole image into memory with no size cap;
		// use http.MaxBytesReader (e.g. 8 MiB) to prevent OOM from a huge upload.
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		to := r.FormValue("targetID")
		caption := r.FormValue("caption")

		// not wait, the result will come back through SSE
		go im.SendImage(bytes, caption, types.GhostID(to))
		w.WriteHeader(http.StatusNoContent)
	}
}
