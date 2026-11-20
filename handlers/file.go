package handlers

import (
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"os"
)

// FileOpener opens completed local file transfers.
type FileOpener interface {
	Open(fileID string) (name string, file *os.File, err error)
}

// File serves a completed incoming file as an attachment. The local path is
// built from the UUID, so a request cannot escape the files directory; the
// original name is metadata from the signed descriptor.
func File(files FileOpener) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, file, err := files.Open(r.PathValue("id"))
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

		disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
		if disposition == "" {
			disposition = "attachment"
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", disposition)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, name, info.ModTime(), file)
	}
}
