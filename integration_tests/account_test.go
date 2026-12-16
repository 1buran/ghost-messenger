//go:build integration

package integration

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/handlers"
	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
	"github.com/1buran/ghost-messenger/ui"
)

// account is one synthetic messenger account served by a fake node. Tests can
// start several accounts independently or connect them through a world.
type account struct {
	world      *world
	alias      string
	id         types.GhostID
	node       types.PeerID
	pub        []byte
	onboarding *fakeOnboarding
	contacts   *contactsBook
	messages   *messageStore
	events     *eventHub
	inbox      *meetInbox
	dispatcher *core.Dispatcher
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

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		_ = ln.Close()
		t.Fatalf("failed to parse listener address: %v", err)
	}

	a.dispatcher = core.NewDispatcher()
	a.dispatcher.RegisterConsumer(sendModel{from: a})
	ctx, cancel := context.WithCancel(t.Context())
	go a.dispatcher.Run(ctx)
	t.Cleanup(cancel)

	mux := http.NewServeMux()
	mux.HandleFunc("/", handlers.Root(
		a.id,
		a.contacts,
		a,
		fakeQuick{},
		a.onboarding,
		fakeSync{},
		nil,
	))
	mux.HandleFunc("POST /onboarding/create", handlers.CreateAccount(a.onboarding))
	mux.HandleFunc("/roster", handlers.Roster(a))
	mux.HandleFunc("/roster/contacts", handlers.Contacts(a, a.dispatcher))
	mux.HandleFunc("/roster/pending", handlers.PendingMeets(a))
	mux.HandleFunc("POST /meet/accept", handlers.AcceptMeet(a))
	mux.HandleFunc("POST /meet/decline", handlers.DeclineMeet(a))
	mux.HandleFunc("GET /settings/devices", handlers.SettingsDevices(
		fakeDeviceStore{},
		a.id,
		"local-device",
		"master-device",
		false,
		nil,
	))
	mux.HandleFunc("/events", a.serveEvents)
	mux.HandleFunc("/share", handlers.Share(a.node, a.id, a.pub, a.contacts))
	mux.HandleFunc("/share/qr", handlers.ShareQR(a.node, a.id, a.pub, a.contacts))
	mux.HandleFunc("POST /contact", handlers.AddContact(a.contacts, meetRequester{from: a}, a.id))
	mux.HandleFunc("/history", handlers.History(a.messages, a.contacts, nil, nil))
	mux.HandleFunc("POST /send", handlers.Send(a.dispatcher, a.contacts))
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

// Render implements handlers.RosterRenderer.
func (a *account) Render() []byte {
	return ui.Roster(a.contactViews(), nil, true)
}

// Contacts implements handlers.ContactsRenderer.
func (a *account) Contacts() []byte {
	var buf bytes.Buffer
	if err := templates.UI.ExecuteTemplate(&buf, "contacts-list", a.contactViews()); err != nil {
		return nil
	}
	return buf.Bytes()
}

func (a *account) contactViews() []ui.ContactView {
	peers := a.contacts.list()
	views := make([]ui.ContactView, 0, len(peers))
	for _, peer := range peers {
		views = append(views, ui.ContactView{
			ID:     peer.id,
			Alias:  peer.alias,
			Online: true,
		})
	}
	sort.Slice(views, func(i, j int) bool {
		return views[i].Alias < views[j].Alias
	})
	return views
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
