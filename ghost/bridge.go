package ghost

import (
	"net"
	"net/http"
	"sync"
)

var (
	servicePort int
	once        sync.Once
)

func startListening() {
	// Init peer:
	initPeer(true)

	// Listening on random port:
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		servicePort = -1
		return
	}

	servicePort = ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleRoot)
	mux.HandleFunc("/ping", handlePing)
	mux.HandleFunc("/peers", handlePeers)
	mux.HandleFunc("/send", handleSend)
	mux.HandleFunc("/events", handleEvents)
	mux.HandleFunc("/set-alias", handleAlias)

	go http.Serve(ln, mux)
}

// StartNode strt server and return port for WebView
func StartNode() int {
	once.Do(startListening)
	return servicePort
}
