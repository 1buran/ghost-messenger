package ghost

import (
	"embed"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/ghost/cache"
	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/handlers"
	"github.com/1buran/ghost-messenger/ghost/identity"
	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/storage/migrations"
	"github.com/1buran/ghost-messenger/ghost/types"
	"github.com/1buran/ghost-messenger/ghost/ui"
)

var (
	servicePort int
	once        sync.Once

	// Version is the build version, overridden by ldflags at build time.
	Version = "v0.0.1"
)

//go:embed static/*
var staticFiles embed.FS

var (
	// Kotlin (android) use it:
	getP2PPort    = func() int { return 0 }
	getPeerID     = func() string { return "" }
	connectToPeer = func(addr string) string { return "Node not ready" }
)

// GetP2PPort returns the libp2p TCP port.
func GetP2PPort() int { return getP2PPort() }

// GetPeerID returns the current node ID.
func GetPeerID() string { return getPeerID() }

// ConnectToPeer connects to the given multiaddr and returns a status message.
func ConnectToPeer(addr string) string { return connectToPeer(addr) }

func init() {
	fixTimezone()
}

func logError(prefix string, err error) {
	fmt.Printf("GHOST: %s: %v\n", prefix, err)
	sse.NotifyAboutError(fmt.Sprintf("✕ %s: %v", prefix, err))
}

func startListening(storagePath string) {
	sse.NotifyAboutTech("⡫ ⟨SYSTEM⟩ Boot...")
	sse.NotifyAboutTech("⢷ Protocol " + protocol.StreamID)
	sse.NotifyAboutTech("⡻ Version " + Version)

	tz, _ := time.Now().Zone()
	sse.NotifyAboutTech("⢤ Local timezone: " + tz)

	store, err := storage.InitStore(storagePath)
	if err != nil {
		logError("init store failed", err)
	}

	migrations.Run(store, sse.NotifyAboutTech, sse.NotifyAboutError)

	priv, err := node.LoadOrCreateKey(store)
	if err != nil {
		logError("load or create key failed", err)
	} else {
		sse.NotifyAboutTech("⡷ Key loaded")
	}

	rid, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		logError("get id from priv key failed", err)
	}

	id := store.GhostID(types.PeerID(rid.String()))
	getPeerID = func() string { return string(id) }

	roster := contacts.NewService(store)
	roster.JoinRoom(node.GlobalRoom)

	sse.NotifyAboutTech("✓ DHT enabled")

	h, err := node.NewHost(priv, true)
	if err != nil {
		logError("create new host failed", err)
		return
	} else {
		sse.NotifyAboutTech(
			fmt.Sprintf("⣟ Node started, use addresses: %q", h.Addrs()))
	}

	getP2PPort = func() int { return node.ExtractPort(h) }
	connectToPeer = func(addr string) string { return node.ConnectToPeer(h, addr) }

	dis := node.NewDiscoveryService(h, store)
	dis.Start()

	alias := roster.Alias(id)
	messenger := chat.NewService(id, alias, node.NewP2PChannel(h, priv), roster, time.Minute)
	ident := identity.NewService(roster, dis, messenger, id, alias)

	mon := ui.NewRosterMonitor(dis, roster)
	mon.Start(id)

	kv := cache.NewCache[string, string]()
	h.SetStreamHandler(protocol.StreamID,
		node.GhostMessageStreamHandler(roster, messenger, kv))

	// Listening on random port:
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		servicePort = -1
		return
	}

	servicePort = ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/", handlers.Root(id, alias))
	mux.HandleFunc("/ping", handlers.Ping)
	mux.HandleFunc("/send", handlers.Send(&messenger))
	mux.HandleFunc("/send-image", handlers.SendImage(&messenger))
	mux.HandleFunc("/events", handlers.Events)
	mux.HandleFunc("/set-alias", handlers.Alias(ident, contacts.ValidateAlias))

	mux.Handle("/static/", http.FileServer(http.FS(staticFiles)))

	go func() { _ = http.Serve(ln, mux) }()
}

// StartNode starts the local HTTP server and returns its port for the WebView.
func StartNode(storagePath string) int {
	once.Do(func() { startListening(storagePath) })
	return servicePort
}
