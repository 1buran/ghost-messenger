// Package ghost is the entry point of Ghost Messenger for Android and the web client.
// It starts the libp2p node, storage, discovery, chat and UI services and exposes
// the local HTTP endpoint used by the WebView.
package ghost

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/core"
	"github.com/1buran/ghost-messenger/ghost/domain"
	"github.com/1buran/ghost-messenger/ghost/handlers"
	"github.com/1buran/ghost-messenger/ghost/identity"
	"github.com/1buran/ghost-messenger/ghost/logging"
	"github.com/1buran/ghost-messenger/ghost/messages"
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

	stopNode  context.CancelFunc
	nodeHost  host.Host
	nodeStore *storage.Storage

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

// logger is the application logger, scoped with the "app" component.
var logger = logging.New("app")

func init() {
	fixTimezone()
}

func startListening(ctx context.Context, storagePath string) {
	dispatch := core.NewDispatcher()
	dispatch.RegisterConsumer(&sse.SSEMessage{})
	dispatch.RegisterConsumer(sse.NewNoticeModel())
	bus := sse.NewBus(dispatch)

	// Every record goes to the console and, through this sink, to the UI log
	// tab: Info and Warn as Tech frames, Error as an Error frame.
	logging.SetSink(func(level slog.Level, text string) {
		if level >= slog.LevelError {
			bus.NotifyError(text)
			return
		}
		bus.NotifyTech(text)
	})

	logger.WithPrefix("⡫").Info("⟨SYSTEM⟩ Boot...")
	logger.WithPrefix("⢷").Info("Protocol " + protocol.StreamID)
	logger.WithPrefix("⡻").Info("Version " + Version)

	tz, _ := time.Now().Zone()
	logger.WithPrefix("⢤").Info("Local timezone: " + tz)

	store, err := storage.InitStore(ctx, storagePath)
	nodeStore = store
	if err != nil {
		logger.Error("init store failed", "error", err)
		// todo: return here (or stop). store is nil on error and
		// migrations.Run(store) below will panic on store.Database().
	}

	migrations.Run(store)

	priv, err := node.LoadOrCreateKey(store)
	if err != nil {
		logger.Error("load or create key failed", "error", err)
	} else {
		logger.WithPrefix("⡷").Info("Key loaded")
	}

	rid, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		logger.Error("get id from priv key failed", "error", err)
	}

	id := store.GhostID(types.PeerID(rid.String()))
	getPeerID = func() string { return string(id) }

	roster := contacts.NewService(store)
	roster.JoinRoom(node.GlobalRoom)

	logger.Success("DHT enabled")

	h, err := node.NewHost(priv, true)
	if err != nil {
		logger.Error("create new host failed", "error", err)
		return
	} else {
		nodeHost = h
		logger.WithPrefix("⣟").Info(fmt.Sprintf("Node started, use addresses: %q", h.Addrs()))
	}

	getP2PPort = func() int { return node.ExtractPort(h) }
	connectToPeer = func(addr string) string { return node.ConnectToPeer(h, addr) }

	dis := node.NewDiscoveryService(h, store, dispatch)
	dis.Start(ctx)

	alias := roster.Alias(id)
	messenger := chat.NewService(id, alias, node.NewP2PChannel(h, priv), roster, time.Minute, bus)

	router, err := messages.NewRouter(roster, messenger, bus)
	if err != nil {
		logger.Error("create message router failed", "error", err)
		return
	}
	dispatch.RegisterConsumer(router)

	outbox, err := messages.NewOutbox(messenger)
	if err != nil {
		logger.Error("create message outbox failed", "error", err)
		return
	}
	dispatch.RegisterConsumer(outbox)

	rosterModel := ui.NewRosterModel(dis, roster, bus, id)
	dispatch.RegisterConsumer(rosterModel)
	rosterTimer := core.NewTimer(ui.RosterRefreshInterval, 15*time.Second)
	dispatch.RegisterConsumer(rosterTimer)
	go dispatch.Run(ctx)
	dispatch.Send(rosterTimer)

	ident := identity.NewService(roster, dis, messenger, id, alias)

	h.SetStreamHandler(protocol.StreamID,
		node.GhostMessageStreamHandler(roster, dispatch))

	// Listening on random port:
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		servicePort = -1
		return
	}

	servicePort = ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/", handlers.Root(id, alias))
	mux.HandleFunc("/ping", handlers.Ping)
	mux.HandleFunc("/send", handlers.Send(dispatch))
	mux.HandleFunc("/send-image", handlers.SendImage(dispatch))
	mux.HandleFunc("/events", handlers.Events(bus))
	mux.HandleFunc("/set-alias", handlers.Alias(ident, domain.ValidateAlias))

	mux.Handle("/static/", http.FileServer(http.FS(staticFiles)))

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		// todo: set ReadTimeout, WriteTimeout and IdleTimeout too, and keep a
		// reference to the server/ln so StopNode can Shutdown it gracefully.
	}
	go func() { _ = server.Serve(ln) }()
}

// StartNode starts the node with a background context and returns the WebView port.
func StartNode(storagePath string) int {
	return startNode(context.Background(), storagePath)
}

// StartNodeWithContext starts the node with the given context and returns the WebView port.
func StartNodeWithContext(ctx context.Context, storagePath string) int {
	return startNode(ctx, storagePath)
}

// StopNode stops the node and releases its resources.
func StopNode() {
	// todo: also shut down the local HTTP server/listener; currently Serve
	// keeps running after StopNode and the port is never released.
	if stopNode != nil {
		stopNode()
	}
	if nodeHost != nil {
		_ = nodeHost.Close()
	}
	if nodeStore != nil {
		_ = nodeStore.Close()
	}
}

func startNode(ctx context.Context, storagePath string) int {
	ctx, cancel := context.WithCancel(ctx)
	stopNode = cancel
	// todo: sync.Once means a failed or stopped node can never be restarted:
	// after the first call startListening is never executed again, and
	// servicePort may stay 0/-1. Consider a restartable start/stop state.
	once.Do(func() { startListening(ctx, storagePath) })
	return servicePort
}
