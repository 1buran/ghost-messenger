// Package ghost is the entry point of Ghost Messenger for Android and the web client.
// It starts the libp2p node, storage, discovery, chat and UI services and exposes
// the local HTTP endpoint used by the WebView.
package ghost

import (
	"context"
	"embed"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/chat"
	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/devicelist"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/files"
	"github.com/1buran/ghost-messenger/handlers"
	"github.com/1buran/ghost-messenger/handshake"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/msglog"
	"github.com/1buran/ghost-messenger/node"
	"github.com/1buran/ghost-messenger/node/device"
	"github.com/1buran/ghost-messenger/node/pairing"
	"github.com/1buran/ghost-messenger/node/syncer/bootstrap"
	"github.com/1buran/ghost-messenger/node/syncer/contactsync"
	"github.com/1buran/ghost-messenger/node/syncer/msgsync"
	"github.com/1buran/ghost-messenger/node/syncer/state"
	"github.com/1buran/ghost-messenger/presence"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/settings"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/storage/migrations"
	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/transfer"
	"github.com/1buran/ghost-messenger/types"
	"github.com/1buran/ghost-messenger/ui"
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

// AppMessageListener receives a one-line preview of every incoming message for
// a native app: the Android app shows it in the notification shade and a
// Wails-based desktop app shows it as an OS notification. The node calls it
// from the goroutines that handle messages, so an implementation has to be safe
// to call from any thread and must return quickly.
type AppMessageListener interface {
	OnIncomingMessage(alias, text, peer string)
}

// DesktopAppController is the desktop shell's page-facing control surface. Quit
// is called on its own goroutine when the page's quit button is pressed; the
// desktop shell implements it by calling its native quit.
type DesktopAppController interface {
	Quit()
}

// messageAdapter adapts a native listener to the sse.AppMessageListener
// contract and narrows the internal GhostID to a plain string at the boundary.
// The listener is fixed when the node starts, so it needs no synchronization; a
// node started without one announces nothing.
type messageAdapter struct {
	listener AppMessageListener
}

// OnIncomingMessage implements sse.AppMessageListener.
func (a messageAdapter) OnIncomingMessage(alias, text string, peer types.GhostID) {
	if a.listener == nil {
		return
	}
	a.listener.OnIncomingMessage(alias, text, string(peer))
}

// logger is the application logger, used to notify user about init progress.
var logger = logging.New("init")

const notificationQueueLimit = 64

func init() {
	fixTimezone()
}

func startListening(ctx context.Context, storagePath string, listener AppMessageListener, controller DesktopAppController) {
	dispatcher := core.NewDispatcher()
	dispatcher.RegisterConsumer(&sse.SSEMessage{})
	debug := os.Getenv("GHOST_DEBUG_LOG") != "" || os.Getenv("GHOST_DEBUG") != ""
	bus := sse.NewBus(dispatcher)
	// Incoming messages are announced to the native app here: Android and the
	// Wails-based desktop shell both install an AppMessageListener, and a
	// notification must not depend on the WebView being alive. A plain web client
	// passes nil.
	if listener != nil {
		bus.SetAppMessageListener(messageAdapter{listener: listener})
	}

	// Every record goes to the console and, through this sink, to the UI log
	// tab. sse.NotifyLog bypasses the dispatcher so log frames keep order.
	logging.SetSink(sse.NotifyLog)

	logger.WithPrefix("⡫").Info("⟨SYSTEM⟩ Boot...")
	logger.WithPrefix("⡻").Info("Version " + Version)

	tz, _ := time.Now().Zone()
	logger.WithPrefix("⢤").Info("Timezone " + tz)

	for _, p := range []string{
		protocol.ChatStreamID,
		protocol.FileStreamID,
		protocol.DeviceControlStreamID,
		protocol.PairDevicesStreamID,
		protocol.PairContactsStreamID,
		protocol.SyncContactsStreamID,
		protocol.SyncCertsStreamID,
		protocol.SyncNodesStreamID,
		protocol.SyncMessagesStreamID,
		protocol.SyncNoticeStreamID,
	} {
		logger.WithPrefix("⢷ protocol").Info(p)
	}

	notifications := make(chan types.GhostID, notificationQueueLimit)
	store, err := storage.InitStore(ctx, storagePath, func(chat types.GhostID) {
		select {
		case notifications <- chat:
		default:
		}
	})
	nodeStore = store
	if err != nil {
		logger.Error("init store failed", "error", err)
		// todo: return here (or stop). store is nil on error and
		// migrations.Run(store) below will panic on store.Database().
	}

	migrations.Run(store)

	preferences, err := settings.NewService(store)
	if err != nil {
		logger.Error("init settings failed", "error", err)
		return
	}

	deviceKey, err := node.LoadKey(store)
	newDevice := errors.Is(err, node.ErrKeyNotFound)
	if err != nil && !newDevice {
		logger.Error("load key failed", "error", err)
		return
	}
	if newDevice {
		// The marker goes before the key: a crash between the two writes must
		// not turn a fresh install into an existing one on the next launch.
		if err := store.SaveRuntime(onboardingPendingKey, []byte{1}); err != nil {
			logger.Warn("failed to save onboarding marker", "error", err)
		}
		deviceKey, err = node.CreateKey(store)
		if err != nil {
			logger.Error("create key failed", "error", err)
			return
		}
	}
	logger.WithPrefix("⡷").Info("Key loaded")

	deviceID, err := identity.DevicePeerID(deviceKey.GetPublic())
	if err != nil {
		logger.Error("failed to derive the device peer id", "error", err)
		return
	}
	desktop := desktopPlatform()
	localName := deviceName(deviceID)
	deviceCert, localEntry, err := loadLocalCert(store, deviceKey, localName, time.Now())
	if err != nil {
		logger.Error("failed to load the local device cert", "error", err)
		return
	}

	id := localEntry.AccountID
	getPeerID = func() string { return string(id) }
	if debug {
		path := "debug-" + string(deviceID) + ".log"
		if err := logging.SetFile(path); err != nil {
			logger.Warn("failed to enable debug log", "path", path, "error", err)
		} else {
			logger.Success("debug log enabled", "path", path)
		}
	}
	accountPub, err := crypto.MarshalPublicKey(localEntry.AccountPub)
	if err != nil {
		logger.Error("failed to marshal the account public key", "error", err)
		return
	}

	// The account private key lives only on the master. There the account key
	// and the master device key are the same, so the legacy PeerID and GhostID
	// stay valid.
	accountKey := deviceKey
	if derived, err := identity.AccountID(deviceKey.GetPublic()); err != nil || derived != id {
		accountKey = nil
	}
	// The master device key is the account key, so the account public key
	// yields the master PeerID. A secondary renders this ID without storing
	// or requesting the master certificate.
	masterID, err := identity.DevicePeerID(localEntry.AccountPub)
	if err != nil {
		logger.Error("failed to derive the master peer id", "error", err)
		return
	}

	pending, pendingErr := onboardingFlag(store, onboardingPendingKey)
	if pendingErr != nil {
		logger.Warn("failed to read onboarding marker", "error", pendingErr)
	}
	done, doneErr := onboardingFlag(store, onboardingDoneKey)
	if doneErr != nil {
		logger.Warn("failed to read onboarding completion", "error", doneErr)
	}
	onboardingActive := onboardingRequired(newDevice, pending, done, accountKey != nil)
	deviceRepo := identity.NewRepo()

	roster := contacts.NewService(store)
	roster.SetSelf(id)
	roster.JoinRoom(node.GlobalRoom)
	if err := roster.EnsureStates(); err != nil {
		logger.Warn("failed to bootstrap contact sync states", "error", err)
	}
	sweeperRuntime := sweeper.NewRuntime(store)
	rmbot := sweeper.NewService(store, sweeperRuntime)
	// A lock in the database at startup is stale: this process holds the
	// Badger directory exclusively.
	if err := sweeperRuntime.ResetLock(); err != nil {
		logger.Warn("failed to reset the sweeper lock", "error", err)
	}

	logger.Success("DHT enabled")

	networkSettings := preferences.Network()
	relayLines := networkSettings.RelayLines()
	logger.WithPrefix("⣾").Info("Network settings",
		"ipv6", networkSettings.IPv6Enabled,
		"nat_port_map", networkSettings.NATPortMap,
		"port_start", networkSettings.PortStart,
		"port_count", networkSettings.PortCount,
		"relays", len(networkSettings.Relays),
		"relay_addresses", len(relayLines))

	if len(relayLines) > 0 {
		logger.Success("Static relay enabled",
			"auto_relay", true,
			"circuit_relay", true,
			"hole_punching", true,
			"force_private_reachability", true)
		logger.WithPrefix("⣫").Info("Statis relay", "addresses", relayLines)
	} else {
		logger.WithPrefix("⊘").Info("Static relay disabled")
	}

	h, err := node.NewHostWithOptions(deviceKey, true, node.HostOptions{
		IPv6:       networkSettings.IPv6Enabled,
		NATPortMap: networkSettings.NATPortMap,
		PortStart:  networkSettings.PortStart,
		PortCount:  networkSettings.PortCount,
		Relays:     networkSettings.Relays,
	})
	if err != nil {
		logger.Error("create new host failed", "error", err)
		return
	} else {
		nodeHost = h
		logger.WithPrefix("⣟").Info("Node started", "addresses", h.Addrs())
		if len(networkSettings.Relays) > 0 {
			node.WatchStaticRelay(ctx, h)
		}
	}

	getP2PPort = func() int { return node.ExtractPort(h) }
	connectToPeer = func(addr string) string { return node.ConnectToPeer(h, addr) }

	deviceService, err := device.NewService(h, deviceCert)
	if err != nil {
		logger.Error("create device service failed", "error", err)
		return
	}
	// Only a secondary can be revoked. The master passes no wipe callback, so
	// even a REVOKE frame naming the master is a no-op locally.
	var wipeRevokedDevice func()
	if accountKey == nil {
		wipeRevokedDevice = func() {
			bus.NotifyRevoked()
			time.Sleep(300 * time.Millisecond)
			StopNode()
			if err := os.RemoveAll(storagePath); err != nil {
				logger.Fail("failed to remove revoked device data", "path", storagePath, "error", err)
				return
			}
			if debug {
				_ = os.Remove("debug-" + string(deviceID) + ".log")
			}
			logger.Warn("revoked device data destroyed", "path", storagePath)
		}
	}
	devices, err := device.NewSession(deviceService, store, deviceRepo, roster, dispatcher, wipeRevokedDevice)
	if err != nil {
		logger.Error("create device session failed", "error", err)
		return
	}

	dis, err := node.NewDiscoveryService(h, store, func(peers []types.PeerID) {
		dispatcher.Dispatch(ui.NearbyUpdate{Peers: peers})
	})
	if err != nil {
		logger.Error("create discovery service failed", "error", err)
		return
	}

	deviceState := state.NewDevices(store)
	nodeState := state.NewNodes(store)
	contactAcks := state.NewContactAcks(store)

	msgProvider, err := msgsync.New(store.MsgLog().Load, deviceState, devices, id)
	if err != nil {
		logger.Error("create msg sync service failed", "error", err)
		return
	}
	h.SetStreamHandler(protocol.SyncMessagesStreamID, msgProvider.Handle)

	msglogHandler, err := messages.NewMsglogHandler(store, id, syncedStateNotifier{bus: bus, roster: roster})
	if err != nil {
		logger.Error("create msg handler failed", "error", err)
		return
	}
	msgSync, err := msgsync.NewSyncer(
		h, id, deviceState, store.MsgLog(), store, notifications, roster, msglogHandler, bus,
	)
	if err != nil {
		logger.Error("create msg syncer failed", "error", err)
		return
	}

	contactNotifier := bootstrap.New(bus, msgSync, bus, onboardingActive)
	syncContacts, err := contactsync.New(
		h, deviceID, deviceKey, accountKey,
		deviceState, nodeState, contactAcks, store,
		roster, contactNotifier, dis,
	)
	if err != nil {
		logger.Error("create contact sync service failed", "error", err)
		return
	}
	syncContacts.SetCertsApplied(msgSync.ResyncConnected)
	// Start contact sync before discovery. Start registers the libp2p notifiee
	// and initializes the account nodes; discovery dials those nodes as soon as
	// its first scan finds them. If discovery starts first, it can connect
	// before the notifiee exists, and the initial pending push would be lost
	// until the next scan.
	syncContacts.Start(ctx)
	msgSync.Start(ctx)
	dis.Start(ctx)
	roster.SetObserver(syncContacts)

	alias := roster.Alias(id)

	fileTransferRepo, err := files.New(store, roster, filepath.Join(storagePath, "files"))
	if err != nil {
		logger.Error("create file transfer repo failed", "error", err)
		return
	}
	// todo: see contacts.SetFileStore: replace this setter with constructor
	// injection after the files/contacts boundary is split.
	roster.SetFileStore(fileTransferRepo)
	messenger := chat.NewService(
		id, alias, node.NewP2PChannel(h, deviceKey), roster, time.Minute, bus, store, fileTransferRepo,
		deviceID, store.MsgLog().Create)

	var deviceAnnouncer pairing.DeviceAnnouncer
	var deviceLists *devicelist.Service
	var deviceRevoker *device.Revoker
	if accountKey != nil {
		deviceRevoker, err = device.NewRevoker(h, store, accountKey, id, deviceID)
		if err != nil {
			logger.Error("create device revoker failed", "error", err)
			return
		}
		deviceRevoker.Start(ctx)
		deviceLists, err = devicelist.NewService(
			accountKey, id, store, roster, messenger, dispatcher, deviceRevoker,
		)
		if err != nil {
			logger.Error("create device list service failed", "error", err)
			return
		}
		if value, ok, err := store.LoadRuntime(devicelist.AnnouncePendingKey); err != nil {
			logger.Warn("failed to read device list announce marker", "error", err)
		} else if ok && string(value) != "done" {
			if err := deviceLists.Broadcast(); err != nil {
				logger.Warn("failed to announce account devices", "error", err)
			} else {
				_ = store.SaveRuntime(devicelist.AnnouncePendingKey, []byte("done"))
			}
		}
		deviceAnnouncer = deviceLists
	}

	pairingService, err := pairing.NewService(
		h, id, accountKey, store, bus, deviceAnnouncer, syncContacts, desktop,
	)
	if err != nil {
		logger.Error("create pairing service failed", "error", err)
		return
	}

	onboarding := newOnboardingState(false, store, nil, localName)
	var onboardingPairing *pairing.Service
	if onboardingActive {
		onboardingPairing, err = pairing.NewService(h, "", nil, store, bus, nil, syncContacts, desktop)
		if err != nil {
			logger.Error("create onboarding pairing service failed", "error", err)
			return
		}
		onboarding = newOnboardingState(true, store, onboardingPairing, localName)
	}

	fileTransferModel, err := files.NewModel(fileTransferRepo, messenger, bus, roster)
	if err != nil {
		logger.Error("create file transfer model failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(fileTransferModel)
	fileProgress, err := files.NewProgress(dispatcher)
	if err != nil {
		logger.Error("create file progress failed", "error", err)
		return
	}
	fileTransferSrv, err := transfer.New(h, fileTransferRepo, fileProgress)
	if err != nil {
		logger.Error("create file transfer service failed", "error", err)
		return
	}

	monitor, err := presence.NewMonitor(dis, roster)
	if err != nil {
		logger.Error("create presence monitor failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(monitor)

	presenceView, err := ui.NewPresenceView(roster, dis, bus)
	if err != nil {
		logger.Error("create presence view failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(presenceView)

	worker, err := messages.NewWorker(store, messenger, bus)
	if err != nil {
		logger.Error("create message worker failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(worker)

	ident := identity.NewService(roster, dis, messenger, id)
	meet, err := handshake.New(roster, messenger, store, dis, id, ident.Alias)
	if err != nil {
		logger.Error("create meet handshake failed", "error", err)
		return
	}
	meet.SetDeviceList(deviceLists)
	meet.SetProtocolDiscovery(dis)
	go meet.Run(ctx)

	botSweeper, err := sweeper.NewSweeper(rmbot, sweeperRuntime, roster, messenger)
	if err != nil {
		logger.Error("create bot sweeper failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(botSweeper)

	saveModel, err := messages.NewSaveModel(store)
	if err != nil {
		logger.Error("create save model failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(saveModel)

	msgLogModel, err := msglog.NewModel(store.MsgLog(), id)
	if err != nil {
		logger.Error("create msglog model failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(msgLogModel)

	deviceListModel, err := devicelist.NewModel(roster, store, messenger)
	if err != nil {
		logger.Error("create device list model failed", "error", err)
		return
	}
	deviceListModel.SetMeetPending(meet)
	dispatcher.RegisterConsumer(deviceListModel)

	reactionModel, err := messages.NewReactionModel(store)
	if err != nil {
		logger.Error("create reaction model failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(reactionModel)

	router, err := messages.NewRouter(roster, bus, rmbot, meet, store, fileTransferRepo)
	if err != nil {
		logger.Error("create message router failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(router)

	ackModel, err := messages.NewAckModel(messenger)
	if err != nil {
		logger.Error("create ack model failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(ackModel)

	outbox, err := messages.NewOutbox(messenger)
	if err != nil {
		logger.Error("create message outbox failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(outbox)

	nearby, err := ui.NewNearbyModel(roster, meet, id, bus)
	if err != nil {
		logger.Error("create nearby model failed", "error", err)
		return
	}
	dispatcher.RegisterConsumer(nearby)

	rosterView, err := ui.NewRosterView(roster, dis, nearby, id)
	if err != nil {
		logger.Error("create roster view failed", "error", err)
		return
	}

	pendingView, err := ui.NewPendingMeetsView(meet)
	if err != nil {
		logger.Error("create pending meets view failed", "error", err)
		return
	}

	presenceTimer := core.NewTimer(presence.RefreshInterval, 15*time.Second)
	dispatcher.RegisterConsumer(presenceTimer)

	queueTimer := core.NewTimer(messages.SweepInterval, time.Minute)
	dispatcher.RegisterConsumer(queueTimer)

	// The browser owns the source File, so an outgoing FILE whose body never
	// started cannot resume after a restart. Mark those stubs failed before the
	// queue recovery tries to deliver their descriptors again.
	if failed, err := fileTransferRepo.FailFileStubs(); err != nil {
		logger.Warn("failed to clean up unfinished file transfers", "error", err)
	} else if len(failed) > 0 {
		logger.Warn("unfinished file transfers marked failed", "count", len(failed))
	}

	go dispatcher.Run(ctx)
	dispatcher.Dispatch(presence.Refresh{})
	dispatcher.Dispatch(presenceTimer)
	dispatcher.Dispatch(messages.RecoverQueue{})
	dispatcher.Dispatch(queueTimer)
	// Cold start: run the bot removal sweeper once if runtime keys from a
	// previous run are left. It does not poll after this.
	dispatcher.Dispatch(sweeper.Sweep{})

	// setting up P2P stream handlers:
	h.SetStreamHandler(protocol.ChatStreamID, node.GhostMessageStreamHandler(ctx, roster, dispatcher, devices, meet))
	h.SetStreamHandler(protocol.SyncContactsStreamID, syncContacts.Handle)
	h.SetStreamHandler(protocol.SyncCertsStreamID, syncContacts.HandleCerts)
	h.SetStreamHandler(protocol.SyncNodesStreamID, syncContacts.HandleNodes)
	h.SetStreamHandler(protocol.DeviceControlStreamID, devices.HandleControl)
	h.SetStreamHandler(protocol.PairContactsStreamID, syncContacts.HandlePairContacts)
	// Onboarding can finish in-process, so the pairing service is selected per
	// stream: the onboarding service joins an account, the regular one adds devices.
	h.SetStreamHandler(protocol.PairDevicesStreamID, func(stream network.Stream) {
		if onboarding.Active() && onboardingPairing != nil {
			onboardingPairing.Handle(stream)
			return
		}
		pairingService.Handle(stream)
	})
	h.SetStreamHandler(protocol.FileStreamID, fileTransferSrv.StreamHandler())

	// Listening on random port:
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		servicePort = -1
		return
	}

	servicePort = ln.Addr().(*net.TCPAddr).Port
	allowedHosts := []string{
		ln.Addr().String(),
		net.JoinHostPort("localhost", strconv.Itoa(servicePort)),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", handlers.Root(id, roster, meet, preferences, onboarding, syncContacts, devices.Revoked, controller != nil))
	if controller != nil {
		mux.HandleFunc("POST /host/quit", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
			go controller.Quit()
		})
	}
	mux.HandleFunc("POST /sync/contacts/status", handlers.SyncContactsStatus(syncContacts, contactNotifier))
	if onboardingActive {
		mux.HandleFunc("POST /onboarding/create", handlers.CreateAccount(onboarding))
		mux.HandleFunc("POST /onboarding/join", handlers.JoinAccount(onboarding))
		mux.HandleFunc("GET /onboarding/qr", handlers.OnboardingQR(onboarding))
	}
	mux.HandleFunc("/ping", handlers.Ping)
	mux.HandleFunc("POST /send", handlers.Send(dispatcher, roster))
	mux.HandleFunc("POST /send-bot", handlers.SendBot(dispatcher, roster, dis))
	mux.HandleFunc("POST /send-image", handlers.SendImage(dispatcher, roster))
	mux.HandleFunc("POST /send-file/start", handlers.SendFileStart(dispatcher, roster))
	mux.HandleFunc("PUT /send-file/body", handlers.SendFileBody(messenger, fileTransferRepo, fileTransferSrv))
	mux.HandleFunc("POST /forward", handlers.Forward(dispatcher, roster))
	mux.HandleFunc("POST /react", handlers.React(dispatcher, roster))
	mux.HandleFunc("POST /react/toggle", handlers.ReactToggle(dispatcher, roster))
	mux.HandleFunc("POST /delete", handlers.Delete(dispatcher, roster))
	mux.HandleFunc("POST /edit", handlers.Edit(dispatcher, roster))
	mux.HandleFunc("POST /settings/quick", handlers.QuickReaction(preferences))
	mux.HandleFunc("POST /settings/network", handlers.NetworkSetting(preferences, node.ParseRelays))
	mux.HandleFunc("POST /settings/pairing", handlers.PairDevice(pairingService))
	mux.HandleFunc("GET /settings/devices", handlers.SettingsDevices(store, id, deviceID, masterID, desktop, dis))
	mux.HandleFunc("POST /settings/devices/revoke", handlers.RevokeDevice(deviceLists, deviceID, masterID))
	mux.HandleFunc("/events", handlers.Events(bus, debug))
	mux.HandleFunc("/roster", handlers.Roster(rosterView))
	mux.HandleFunc("/roster/contacts", handlers.Contacts(rosterView, dispatcher))
	mux.HandleFunc("/roster/pending", handlers.PendingMeets(pendingView))
	mux.HandleFunc("/history", handlers.History(store, roster, fileTransferRepo, dis))
	mux.HandleFunc("GET /history/updates", handlers.HistoryUpdates(store, roster, fileTransferRepo))
	mux.HandleFunc("/bot-menu", handlers.BotMenu(roster, dis))
	mux.HandleFunc("/search", handlers.Search(store, roster, fileTransferRepo))
	mux.HandleFunc("GET /file/{id}", handlers.File(fileTransferRepo))
	mux.HandleFunc("POST /set-alias", handlers.Alias(ident, domain.ValidateAlias))
	mux.HandleFunc("/share", handlers.Share(deviceID, id, accountPub, roster))
	mux.HandleFunc("/share/qr", handlers.ShareQR(deviceID, id, accountPub, roster))
	mux.HandleFunc("POST /contact", handlers.AddContact(roster, meet, id))
	mux.HandleFunc("DELETE /contact", handlers.RemoveContact(roster, rmbot, dispatcher))
	mux.HandleFunc("GET /contacts/tags/{id}", handlers.ContactTags(roster, ui.TagsPanel))
	mux.HandleFunc("PUT /contacts/tags/{id}", handlers.AddContactTag(roster, ui.TagsPanel))
	mux.HandleFunc("DELETE /contacts/tags/{id}", handlers.RemoveContactTag(roster, ui.TagsPanel))
	mux.HandleFunc("POST /meet", handlers.RequestMeet(meet, dispatcher))
	mux.HandleFunc("POST /meet/accept", handlers.AcceptMeet(meet))
	mux.HandleFunc("POST /meet/decline", handlers.DeclineMeet(meet))

	mux.Handle("/static/", http.FileServer(http.FS(staticFiles)))

	server := &http.Server{
		Handler:           handlers.Guard(mux, allowedHosts...),
		ReadHeaderTimeout: 10 * time.Second,
		// todo: set ReadTimeout, WriteTimeout and IdleTimeout too, and keep a
		// reference to the server/ln so StopNode can Shutdown it gracefully.
	}
	go func() { _ = server.Serve(ln) }()
}

// StartNode starts the node with a background context and returns the WebView
// port. Every accepted incoming message is announced to the listener, which may
// be nil; the Android app installs one.
func StartNode(storagePath string, listener AppMessageListener) int {
	return startNode(context.Background(), storagePath, listener, nil)
}

// StartNodeWithContext starts the node with the given context and returns the
// WebView port. A desktop shell passes an AppMessageListener for incoming
// notifications and a DesktopAppController for page-driven app actions; a plain
// web client passes nil for both.
func StartNodeWithContext(ctx context.Context, storagePath string, listener AppMessageListener, controller DesktopAppController) int {
	return startNode(ctx, storagePath, listener, controller)
}

// StopNode stops the node and releases its resources.
func StopNode() {
	// todo: also shut down the local HTTP server and its listener (see
	// startNode): Serve keeps running after StopNode and the loopback port is
	// never released.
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

// todo: make the node restartable, so a client can stop and start it inside one
// process. The Android app needs this: the node lives in a foreground service,
// and the app has to kill the whole process on exit today, because a second
// StartNode would hand out the port of a listener that StopNode left running.
// The work is:
//   - drop the once guard and the once variable and protect the state instead,
//     so a failed or a stopped node can be started again;
//   - keep a reference to the http.Server and its listener and shut them down in
//     StopNode, releasing the loopback port;
//   - reset servicePort, stopNode, nodeHost, nodeStore and the getP2PPort,
//     getPeerID, connectToPeer hooks, so nothing points at the old node.
func startNode(ctx context.Context, storagePath string, listener AppMessageListener, controller DesktopAppController) int {
	ctx, cancel := context.WithCancel(ctx)
	stopNode = cancel
	once.Do(func() { startListening(ctx, storagePath, listener, controller) })
	return servicePort
}
