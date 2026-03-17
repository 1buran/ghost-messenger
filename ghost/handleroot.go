package ghost

import (
	"fmt"
	"net/http"
)

func handleRoot(w http.ResponseWriter, r *http.Request) {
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
                    <p></p>
					<div class="card">
						<h3>Neighbours:</h3>
						<div id="peer-list" hx-get="/peers" hx-trigger="every 3s">
							Search for peers...
						</div>
					</div>
                    <button hx-get="/peers" hx-target="#peer-list">Refresh peers</button>
				</body>
			</html>
		`, peerID)
}
