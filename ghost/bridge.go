package ghost

import (
	"embed"
	"fmt"
	"net"
	"net/http"
	"sync"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/storage"
)

var (
	servicePort int
	once        sync.Once
)

//go:embed static/*
var staticFiles embed.FS

func startListening(storagePath string) {
	store, err := storage.InitStore(storagePath)
	if err != nil {
		fmt.Printf("GHOST: Store error: %v\n", err)
	}

	priv, err := LoadOrCreateKey(store)
	if err != nil {
		fmt.Printf("GHOST: LoadOrCreateKey error: %v\n", err)
	}

	roster := contacts.NewService(store)

	// Init peer:
	go func() {
		initPeer(roster, priv, true)
	}()

	// Listening on random port:
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		servicePort = -1
		return
	}

	servicePort = ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleRoot(roster))
	mux.HandleFunc("/ping", handlePing)
	mux.HandleFunc("/send", handleSend(roster))
	mux.HandleFunc("/events", handleEvents)
	mux.HandleFunc("/set-alias", handleAlias(roster, contacts.ValidateAlias))

	mux.Handle("/static/", http.FileServer(http.FS(staticFiles)))

	go http.Serve(ln, mux)
}

// StartNode strt server and return port for WebView
func StartNode(storagePath string) int {
	once.Do(func() { startListening(storagePath) })
	return servicePort
}
