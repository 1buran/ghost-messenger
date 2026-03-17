package ghost

import (
	"fmt"
	"net/http"
)

var (
	messageChan = make(chan string, 10)
)

func handleEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	for {
		select {
		case msg := <-messageChan:
			// HTMX expects format "data: ..."
			fmt.Fprintf(w, "data: <div class='text-cyan-300 border-b border-purple-900 py-1 text-xs'>%s</div>\n\n", msg)
			w.(http.Flusher).Flush()
		case <-r.Context().Done():
			return
		}
	}
}
