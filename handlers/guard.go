package handlers

import (
	"net/http"
	"strings"
)

// Guard protects the local HTTP server. It accepts only the loopback hosts the
// UI is served from and rejects cross-site state-changing requests, so a page
// from another site cannot drive the API through the browser.
func Guard(next http.Handler, allowedHosts ...string) http.Handler {
	allowed := make(map[string]struct{}, len(allowedHosts))
	for _, host := range allowedHosts {
		allowed[strings.ToLower(host)] = struct{}{}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if _, ok := allowed[host]; !ok {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}

		if isMutating(r.Method) {
			origin := strings.ToLower(r.Header.Get("Origin"))
			site := strings.ToLower(r.Header.Get("Sec-Fetch-Site"))
			switch {
			case origin == "" && site == "":
				http.Error(w, "missing request origin", http.StatusForbidden)
				return
			case origin != "" && origin != "http://"+host:
				http.Error(w, "cross-origin request rejected", http.StatusForbidden)
				return
			case site != "" && site != "same-origin" && site != "none":
				http.Error(w, "cross-site request rejected", http.StatusForbidden)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// isMutating reports whether method may change server state.
func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
