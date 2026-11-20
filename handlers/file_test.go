package handlers

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/files"
)

func TestFileServesAttachment(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "stored")
	if err := os.WriteFile(path, []byte("payload"), 0o600); err != nil {
		t.Fatalf("❌ failed to write test file: %v", err)
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/file/file-1", nil)
	req.SetPathValue("id", "file-1")
	File(fakeFileOpener{name: "film.mkv", path: path})(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200", rr.Code)
	}
	if got := rr.Body.String(); got != "payload" {
		t.Fatalf("❌ body = %q, want payload", got)
	}
	for header, want := range map[string]string{
		"Content-Type":           "application/octet-stream",
		"Content-Disposition":    "attachment; filename=film.mkv",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
	} {
		if got := rr.Header().Get(header); got != want {
			t.Errorf("❌ %s = %q, want %q", header, got, want)
		}
	}
}

func TestFileServesRange(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "stored")
	if err := os.WriteFile(path, []byte("payload"), 0o600); err != nil {
		t.Fatalf("❌ failed to write test file: %v", err)
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/file/file-1", nil)
	req.SetPathValue("id", "file-1")
	req.Header.Set("Range", "bytes=0-3")
	File(fakeFileOpener{name: "film.mkv", path: path})(rr, req)

	if rr.Code != http.StatusPartialContent {
		t.Fatalf("❌ status = %d, want 206", rr.Code)
	}
	if got := rr.Body.String(); got != "payl" {
		t.Fatalf("❌ body = %q, want payl", got)
	}
}

func TestFileServesMediaInline(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		mime string
	}{
		{name: "song.mp3", mime: "audio/mpeg"},
		{name: "film.mp4", mime: "video/mp4"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "stored")
			if err := os.WriteFile(path, []byte("payload"), 0o600); err != nil {
				t.Fatalf("❌ failed to write test file: %v", err)
			}

			rr := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/file/file-1", nil)
			req.SetPathValue("id", "file-1")
			req.Header.Set("Range", "bytes=0-3")
			File(fakeFileOpener{name: tt.name, mime: tt.mime, path: path})(rr, req)

			if rr.Code != http.StatusPartialContent {
				t.Fatalf("❌ status = %d, want 206", rr.Code)
			}
			if got := rr.Body.String(); got != "payl" {
				t.Fatalf("❌ body = %q, want payl", got)
			}
			for header, want := range map[string]string{
				"Content-Type":           tt.mime,
				"Content-Disposition":    "inline",
				"Accept-Ranges":          "bytes",
				"X-Content-Type-Options": "nosniff",
				"Cache-Control":          "no-store",
			} {
				if got := rr.Header().Get(header); got != want {
					t.Errorf("❌ %s = %q, want %q", header, got, want)
				}
			}
		})
	}
}

func TestFileForcesUnsafeMIMEToAttachment(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "stored")
	if err := os.WriteFile(path, []byte("payload"), 0o600); err != nil {
		t.Fatalf("❌ failed to write test file: %v", err)
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/file/file-1", nil)
	req.SetPathValue("id", "file-1")
	File(fakeFileOpener{name: "page.html", mime: "text/html", path: path})(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200", rr.Code)
	}
	for header, want := range map[string]string{
		"Content-Type":        "application/octet-stream",
		"Content-Disposition": "attachment; filename=page.html",
	} {
		if got := rr.Header().Get(header); got != want {
			t.Errorf("❌ %s = %q, want %q", header, got, want)
		}
	}
}

func TestFileMapsErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		code int
		want string
	}{
		{name: "not ready", err: fs.ErrNotExist, code: http.StatusConflict, want: "file is not ready"},
		{name: "not found", err: errors.New("file transfer is not incoming"), code: http.StatusNotFound, want: "404 page not found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rr := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/file/file-1", nil)
			req.SetPathValue("id", "file-1")
			File(fakeFileOpener{err: tt.err})(rr, req)

			if rr.Code != tt.code {
				t.Fatalf("❌ status = %d, want %d", rr.Code, tt.code)
			}
			if !strings.Contains(rr.Body.String(), tt.want) {
				t.Fatalf("❌ body = %q, want it to contain %q", rr.Body.String(), tt.want)
			}
		})
	}
}

type fakeFileOpener struct {
	name string
	mime string
	path string
	err  error
}

func (o fakeFileOpener) Open(string) (files.FileTransfer, *os.File, error) {
	if o.err != nil {
		return files.FileTransfer{}, nil, o.err
	}
	f, err := os.Open(o.path)
	if err != nil {
		return files.FileTransfer{}, nil, err
	}
	return files.FileTransfer{Name: o.name, MIME: o.mime}, f, nil
}
