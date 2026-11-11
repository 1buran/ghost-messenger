package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGuard(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		method   string
		target   string
		host     string
		origin   string
		site     string
		want     int
		wantNext bool
	}{
		{
			name:     "same origin mutation",
			method:   http.MethodPost,
			target:   "http://127.0.0.1:1234/send",
			origin:   "http://127.0.0.1:1234",
			site:     "same-origin",
			want:     http.StatusNoContent,
			wantNext: true,
		},
		{
			name:     "same origin without sec-fetch-site",
			method:   http.MethodPost,
			target:   "http://127.0.0.1:1234/send",
			origin:   "http://127.0.0.1:1234",
			want:     http.StatusNoContent,
			wantNext: true,
		},
		{
			name:     "localhost mutation",
			method:   http.MethodPost,
			target:   "http://localhost:1234/send",
			origin:   "http://localhost:1234",
			site:     "same-origin",
			want:     http.StatusNoContent,
			wantNext: true,
		},
		{
			name:     "foreign host",
			method:   http.MethodPost,
			target:   "http://evil.example:1234/send",
			origin:   "http://evil.example:1234",
			site:     "same-origin",
			want:     http.StatusForbidden,
			wantNext: false,
		},
		{
			name:     "foreign host get",
			method:   http.MethodGet,
			target:   "http://evil.example:1234/",
			want:     http.StatusForbidden,
			wantNext: false,
		},
		{
			name:     "cross origin",
			method:   http.MethodPost,
			target:   "http://127.0.0.1:1234/send",
			origin:   "http://evil.example",
			site:     "same-origin",
			want:     http.StatusForbidden,
			wantNext: false,
		},
		{
			name:     "cross site",
			method:   http.MethodPost,
			target:   "http://127.0.0.1:1234/send",
			origin:   "http://127.0.0.1:1234",
			site:     "cross-site",
			want:     http.StatusForbidden,
			wantNext: false,
		},
		{
			name:     "cross site delete",
			method:   http.MethodDelete,
			target:   "http://127.0.0.1:1234/contact",
			origin:   "http://127.0.0.1:1234",
			site:     "cross-site",
			want:     http.StatusForbidden,
			wantNext: false,
		},
		{
			name:     "missing origin headers",
			method:   http.MethodPost,
			target:   "http://127.0.0.1:1234/send",
			want:     http.StatusForbidden,
			wantNext: false,
		},
		{
			name:     "safe request without origin",
			method:   http.MethodGet,
			target:   "http://127.0.0.1:1234/roster",
			want:     http.StatusNoContent,
			wantNext: true,
		},
		{
			name:     "sec-fetch-site only",
			method:   http.MethodPost,
			target:   "http://127.0.0.1:1234/send",
			site:     "same-origin",
			want:     http.StatusNoContent,
			wantNext: true,
		},
		{
			name:     "user initiated navigation",
			method:   http.MethodPost,
			target:   "http://127.0.0.1:1234/send",
			site:     "none",
			want:     http.StatusNoContent,
			wantNext: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(context.Background(), tt.method, tt.target, nil)
			if tt.host != "" {
				req.Host = tt.host
			}
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.site != "" {
				req.Header.Set("Sec-Fetch-Site", tt.site)
			}

			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			})

			rr := httptest.NewRecorder()
			Guard(next, "127.0.0.1:1234", "localhost:1234").ServeHTTP(rr, req)

			if rr.Code != tt.want {
				t.Fatalf("❌ status = %d, want %d", rr.Code, tt.want)
			}
			if called != tt.wantNext {
				t.Fatalf("❌ next called = %v, want %v", called, tt.wantNext)
			}
		})
	}
}
