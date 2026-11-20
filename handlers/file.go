package handlers

import (
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/1buran/ghost-messenger/files"
)

// FileOpener opens completed local file transfers.
type FileOpener interface {
	Open(fileID string) (files.FileTransfer, *os.File, error)
}

// File serves a completed incoming file. Audio and video are sent inline so the
// browser can use its native player and Range requests for seeking; everything
// else is forced to download. The local path is built from the UUID, so a
// request cannot escape the files directory; the original name is metadata from
// the signed descriptor.
func File(opener FileOpener) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ft, file, err := opener.Open(r.PathValue("id"))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			http.Error(w, "file is not ready", http.StatusConflict)
			return
		case err != nil:
			http.NotFound(w, r)
			return
		}
		defer func() { _ = file.Close() }()

		info, err := file.Stat()
		if err != nil {
			http.Error(w, "failed to read file", http.StatusInternalServerError)
			return
		}

		mediaType, _, _ := mime.ParseMediaType(ft.MIME)
		switch {
		case strings.HasPrefix(mediaType, "audio/"), strings.HasPrefix(mediaType, "video/"):
			w.Header().Set("Content-Type", mediaType)
			w.Header().Set("Content-Disposition", "inline")
		default:
			disposition := mime.FormatMediaType("attachment", map[string]string{"filename": ft.Name})
			if disposition == "" {
				disposition = "attachment"
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", disposition)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, ft.Name, info.ModTime(), file)
	}
}
