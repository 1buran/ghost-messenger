//go:build integration

package integration

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/chat"
	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/handlers"
	"github.com/1buran/ghost-messenger/handshake"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/settings"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/types"
	"github.com/1buran/ghost-messenger/ui"
)

// meetService is the real MEET handshake surface used by the handlers, the
// message router and the pending-meets view.
type meetService interface {
	Request(node types.PeerID) error
	AcceptIncoming(id types.GhostID) error
	DeclineIncoming(id types.GhostID) error
	NextIncoming() (types.GhostID, string, bool)
	EachIncoming(fn func(id types.GhostID, alias string) bool) error
	Pending(node types.PeerID) bool
	PeerRequested(from types.GhostID, node types.PeerID, alias string) (handshake.RequestResult, error)
	PeerAccepted(from types.GhostID, node types.PeerID, alias string) (bool, error)
	PeerDeclined(from types.GhostID, node types.PeerID) (bool, error)
	PeerDelivered(from types.GhostID, node types.PeerID) error
	PeerUpdated(from types.GhostID, alias string) (bool, error)
}

// account is one synthetic messenger account: the real core services wired to
// a temporary Badger storage and the fake in-memory transport.
type account struct {
	world      *world
	alias      string
	id         types.GhostID
	node       types.PeerID
	pub        []byte
	onboarding *fakeOnboarding
	dispatcher *core.Dispatcher
	events     *eventHub
	store      *storage.Storage
	roster     *contacts.Service
	meet       meetService
	prefs      *settings.Service
	rmbot      *sweeper.Service
}

// start serves the real handlers, templates and built web client without
// starting a libp2p node, a DHT or any other network listener besides the
// local loopback HTTP port.
func (a *account) start(t *testing.T) string {
	t.Helper()

	staticRoot := filepath.Join("..", "static")
	if _, err := os.Stat(filepath.Join(staticRoot, "dist", "ghost.js")); err != nil {
		t.Fatalf("built web client is missing, run npm run build: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	store, err := storage.InitStore(ctx, t.TempDir(), func(types.GhostID) {})
	if err != nil {
		cancel()
		t.Fatalf("failed to open storage: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	t.Cleanup(cancel)

	roster := contacts.NewService(store)
	roster.SetSelf(a.id)
	roster.SetAlias(a.id, a.alias)

	dispatcher := core.NewDispatcher()
	dispatcher.RegisterConsumer(sseFrames{hub: a.events})
	bus := sse.NewBus(dispatcher)

	prefs, err := settings.NewService(store)
	if err != nil {
		t.Fatalf("failed to create settings service: %v", err)
	}

	messenger := chat.NewService(
		a.id,
		roster.Alias(a.id),
		worldChannel{from: a},
		roster,
		time.Minute,
		bus,
		store,
		nil,
		a.node,
		nil,
	)

	rmbotRuntime := sweeper.NewRuntime(store)
	rmbot := sweeper.NewService(store, rmbotRuntime)

	meet, err := handshake.New(
		roster,
		messenger,
		store,
		worldConnector{from: a},
		a.id,
		func() string { return roster.Alias(a.id) },
	)
	if err != nil {
		t.Fatalf("failed to create meet service: %v", err)
	}

	saveModel, err := messages.NewSaveModel(store)
	if err != nil {
		t.Fatalf("failed to create save model: %v", err)
	}
	reactionModel, err := messages.NewReactionModel(store)
	if err != nil {
		t.Fatalf("failed to create reaction model: %v", err)
	}
	router, err := messages.NewRouter(roster, bus, rmbot, meet, store, nil)
	if err != nil {
		t.Fatalf("failed to create message router: %v", err)
	}
	ackModel, err := messages.NewAckModel(messenger)
	if err != nil {
		t.Fatalf("failed to create ack model: %v", err)
	}
	outbox, err := messages.NewOutbox(messenger)
	if err != nil {
		t.Fatalf("failed to create outbox: %v", err)
	}
	worker, err := messages.NewWorker(store, messenger, bus)
	if err != nil {
		t.Fatalf("failed to create message worker: %v", err)
	}
	for _, model := range []core.Model{saveModel, reactionModel, router, ackModel, outbox, worker} {
		dispatcher.RegisterConsumer(model)
	}

	a.store = store
	a.roster = roster
	a.prefs = prefs
	a.meet = meet
	a.dispatcher = dispatcher
	a.rmbot = rmbot

	rosterView, err := ui.NewRosterView(roster, connectedPeers{account: a}, nil, a.id)
	if err != nil {
		t.Fatalf("failed to create roster view: %v", err)
	}
	pendingView, err := ui.NewPendingMeetsView(meet)
	if err != nil {
		t.Fatalf("failed to create pending meets view: %v", err)
	}

	go dispatcher.Run(ctx)
	go meet.Run(ctx)

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		_ = ln.Close()
		t.Fatalf("failed to parse listener address: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", handlers.Root(a.id, roster, meet, prefs, a.onboarding, fakeSync{}, nil, false))
	mux.HandleFunc("POST /onboarding/create", handlers.CreateAccount(a.onboarding))
	mux.HandleFunc("/roster", handlers.Roster(rosterView))
	mux.HandleFunc("/roster/contacts", handlers.Contacts(rosterView, dispatcher))
	mux.HandleFunc("GET /contacts/tags/{id}", handlers.ContactTags(roster, ui.TagsPanel))
	mux.HandleFunc("PUT /contacts/tags/{id}", handlers.AddContactTag(roster, ui.TagsPanel))
	mux.HandleFunc("DELETE /contacts/tags/{id}", handlers.RemoveContactTag(roster, ui.TagsPanel))
	mux.HandleFunc("/roster/pending", handlers.PendingMeets(pendingView))
	mux.HandleFunc("POST /meet", handlers.RequestMeet(meet, dispatcher))
	mux.HandleFunc("POST /meet/accept", handlers.AcceptMeet(meet))
	mux.HandleFunc("POST /meet/decline", handlers.DeclineMeet(meet))
	mux.HandleFunc("GET /settings/devices", handlers.SettingsDevices(
		store,
		a.id,
		"local-device",
		"master-device",
		false,
		nil,
	))
	mux.HandleFunc("POST /settings/quick", handlers.QuickReaction(prefs))
	mux.HandleFunc("/events", a.serveEvents)
	mux.HandleFunc("/share", handlers.Share(a.node, a.id, a.pub, roster))
	mux.HandleFunc("/share/qr", handlers.ShareQR(a.node, a.id, a.pub, roster))
	mux.HandleFunc("POST /contact", handlers.AddContact(roster, meet, a.id))
	mux.HandleFunc("DELETE /contact", handlers.RemoveContact(roster, rmbot, dispatcher))
	mux.HandleFunc("/history", handlers.History(store, roster, nil, nil))
	mux.HandleFunc("/history/updates", handlers.HistoryUpdates(store, roster, nil))
	mux.HandleFunc("POST /send", handlers.Send(dispatcher, roster))
	mux.HandleFunc("POST /forward", handlers.Forward(dispatcher, roster))
	mux.HandleFunc("POST /edit", handlers.Edit(dispatcher, roster))
	mux.HandleFunc("POST /delete", handlers.Delete(dispatcher, roster))
	mux.HandleFunc("POST /react", handlers.React(dispatcher, roster))
	mux.HandleFunc("POST /react/toggle", handlers.ReactToggle(dispatcher, roster))
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(staticRoot))))

	allowed := []string{host + ":" + port, "localhost:" + port}
	server := &http.Server{
		Handler:           handlers.Guard(mux, allowed...),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() { _ = server.Serve(ln) }()
	t.Cleanup(func() { _ = server.Close() })

	return "http://" + ln.Addr().String()
}

// connectedPeers reports every other account in the world as connected: the
// in-memory world has no disconnected nodes.
type connectedPeers struct {
	account *account
}

func (c connectedPeers) ConnectedPeers() (peers, bots []types.PeerID) {
	for _, other := range c.account.world.accounts {
		if other.node != c.account.node {
			peers = append(peers, other.node)
		}
	}
	return peers, nil
}

func (a *account) serveEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		return
	}
	flusher.Flush()

	frames, unsubscribe := a.events.subscribe()
	defer unsubscribe()

	for {
		select {
		case frame := <-frames:
			if _, err := w.Write(frame); err != nil {
				return
			}
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}
