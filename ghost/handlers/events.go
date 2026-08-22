package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/ghost/sse"
)

// InfoNotifier is the only notification this handler needs.
type InfoNotifier interface {
	NotifyInfo(text string)
}

func Events(notifier InfoNotifier) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("Access-Control-Allow-Origin", "*")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
			return
		}

		notifier.NotifyInfo("system is loaded, you are online") // todo: fix deadlock of SSE

		for {
			select {
			case msg := <-sse.SSEMEssageBus:
				// todo: this shared channel is consumed by every /events client, so
				// with 2+ connected UIs each client receives only a random subset of
				// messages. Move to a pub/sub broker with per-client queues.
				// HTMX expects format "data: ..."
				if _, err := w.Write(msg.Bytes()); err != nil {
					return // connection is closed
				}
				flusher.Flush()
			case <-r.Context().Done():
				return
			}
		}
	}
}
