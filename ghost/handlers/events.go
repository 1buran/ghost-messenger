package handlers

import (
	"net/http"
	"sync/atomic"

	"github.com/1buran/ghost-messenger/ghost/sse"
)

// InfoNotifier is the only notification this handler needs.
type InfoNotifier interface {
	NotifyInfo(text string)
}

// eventsActive guards the /events endpoint: only one SSE client may be
// connected at a time, because the UI state lives on the client and a
// second window would receive only a random subset of the frames.
var eventsActive atomic.Bool

func Events(notifier InfoNotifier) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		if !eventsActive.CompareAndSwap(false, true) {
			http.Error(w, "events stream is already open", http.StatusConflict)
			return
		}
		defer eventsActive.Store(false)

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
				// the shared channel is intentional: the gate above allows
				// only one /events client at a time.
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
