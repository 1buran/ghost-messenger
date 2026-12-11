package handlers

import (
	"net/http"
	"sync/atomic"
	"time"

	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/sse"
)

// InfoNotifier is the only notification this handler needs.
type InfoNotifier interface {
	NotifyInfo(text string)
}

// eventsActive guards the /events endpoint: only one SSE client may be
// connected at a time, because the UI state lives on the client and a
// second window would receive only a random subset of the frames.
var eventsActive atomic.Bool

// writeTimeout bounds a single frame write. While a client is attached, log
// delivery blocks until the frame is taken, so a suspended or stalled client
// has to fail the write and be dropped instead of freezing the node. The
// deadline is renewed before every frame, so a healthy client keeps its
// connection.
const writeTimeout = 10 * time.Second

type frameWriter func(http.ResponseWriter, []byte) error

func Events(notifier InfoNotifier, debug bool) func(http.ResponseWriter, *http.Request) {
	if debug {
		return events(notifier, writeFrameDebug)
	}
	return events(notifier, writeFrame)
}

func events(notifier InfoNotifier, write frameWriter) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		if !eventsActive.CompareAndSwap(false, true) {
			http.Error(w, "events stream is already open", http.StatusConflict)
			return
		}
		defer eventsActive.Store(false)

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
			return
		}

		controller := http.NewResponseController(w)

		notifier.NotifyInfo("system is loaded, you are online") // todo: fix deadlock of SSE

		for {
			select {
			case msg := <-sse.SSEMEssageBus:
				// the shared channel is intentional: the gate above allows
				// only one /events client at a time.
				// HTMX expects format "data: ..."
				// Unsupported writers ignore the deadline; the scheduler still
				// enforces it for the standard net/http writer.
				_ = controller.SetWriteDeadline(time.Now().Add(writeTimeout))
				if err := write(w, msg.Bytes()); err != nil {
					return // connection is closed or too slow to keep up
				}
				flusher.Flush()
			case <-r.Context().Done():
				return
			}
		}
	}
}

func writeFrame(w http.ResponseWriter, frame []byte) error {
	_, err := w.Write(frame)
	return err
}

func writeFrameDebug(w http.ResponseWriter, frame []byte) error {
	logging.WriteDebugFile("SSE", frame)
	_, err := w.Write(frame)
	return err
}
