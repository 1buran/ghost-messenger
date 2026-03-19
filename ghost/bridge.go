package ghost

import (
	"fmt"
	"net"
	"net/http"
	"sync"
)

var (
	servicePort int
	once        sync.Once
)

func startListening(storagePath string) {
	if err := InitStore(storagePath); err != nil {
		fmt.Printf("GHOST: Store error: %v\n", err)
	}

	priv, err := LoadOrCreateKey()
	if err != nil {
		fmt.Printf("GHOST: LoadOrCreateKey error: %v\n", err)
	}

	// Init peer:
	initPeer(priv, true)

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
func StartNode(storagePath string) int {
	once.Do(func() { startListening(storagePath) })
	return servicePort
}
