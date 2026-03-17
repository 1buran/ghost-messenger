package ghost

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
)

var (
	servicePort int
	once        sync.Once
)

func startListening() {
	// Init peer:
	initPeer()

	// Listening on random port:
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		servicePort = -1
		return
	}

	servicePort = ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `
			<html>
				<head>
					<meta name="viewport" content="width=device-width, initial-scale=1.0">
                    <script src="https://cdn.jsdelivr.net/npm/htmx.org@2.0.8/dist/htmx.min.js"
                            integrity="sha384-/TgkGk7p307TH7EXJDuUlgG3Ce1UVolAOFopFekQkkXihi5u/6OCvVKyz1W+idaz"
                            crossorigin="anonymous"></script>
					<style>
						body { font-family: sans-serif; padding: 20px; background: #f0f2f5; }
						.card { background: white; padding: 20px; border-radius: 10px; box-shadow: 0 2px 5px rgba(0,0,0,0.1); }
						button { background: #007bff; color: white; border: none; padding: 10px 20px; border-radius: 5px; }
                        .peer-id { font-family: monospace; color: #1e1a4d; word-break: break-all; font-size: 0.9em; margin-top: 10px; }
					</style>
				</head>
				<body>
					<div class="card">
						<h1>GHOST P2P 👻</h1>
						<p>Peer ID: </p>
                        <div class="peer-id">%s</div>
						<div id="status">Push the button to ping the core:</div>
						<button hx-get="/ping" hx-target="#status" hx-swap="innerHTML">Ping</button>
					</div>
				</body>
			</html>
		`, peerID)
	})

	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "<b>Pong!</b> Server time: %s", time.Now().String()) // just a test dynamic updates
	})

	go http.Serve(ln, mux)
}

// StartNode strt server and return port for WebView
func StartNode() int {
	once.Do(startListening)
	return servicePort
}
