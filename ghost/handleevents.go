package ghost

import (
	"fmt"
	"net/http"
)

func handleEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
		return
	}

	NotifyAboutTech("⟨online⟩") // todo: fix deadlock of SSE

	for {
		select {
		case msg := <-SSEMEssageBus:
			// HTMX expects format "data: ..."
			fmt.Fprint(w, msg.String())
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}
