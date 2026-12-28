package handlers

import (
	"context"
	"html/template"
	"net/http"
	"time"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
)

const onboardingRedirectDelay = 1200 * time.Millisecond

// PendingMeetSource exposes the first pending incoming meet request.
type PendingMeetSource interface {
	NextIncoming() (id types.GhostID, alias string, ok bool)
}

// SettingsSource provides the preferences rendered on the settings screen.
type SettingsSource interface {
	QuickReactions() []domain.Reaction
	Network() domain.Network
}

// ContactsSyncer requests the initial contact snapshot and reports whether it
// was applied and whether the process still needs a restart.
type ContactsSyncer interface {
	Synced() bool
	RestartRequired() bool
	RequestContacts(ctx context.Context) error
}

// Root renders the client. The alias and quick reactions are read on every
// request: they change at runtime, and a value captured when the node started
// would keep the old name in the name field and on the settings screen. A
// pending meet request is rendered with the page too, so a request stored
// before a restart is shown again instead of waiting for the next MEET.
func Root(
	myPeerID types.GhostID,
	alias Aliaser,
	meet PendingMeetSource,
	prefs SettingsSource,
	onboarding OnboardingSource,
	syncContacts ContactsSyncer,
	revoked func() bool,
	canQuit bool,
) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		if revoked != nil && revoked() {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusGone)
			if err := templates.UI.ExecuteTemplate(w, "revoked", nil); err != nil {
				_, _ = w.Write([]byte("This device has been revoked."))
			}
			return
		}
		network := prefs.Network()
		data := struct {
			PeerID         types.GhostID
			Meet           string
			Pending        template.HTML
			QuickReactions []domain.Reaction
			QuickPalette   []domain.ReactionGroup
			ReactionGroups []domain.ReactionGroup
			Network        NetworkView
			Onboarding     bool
			JoinLink       string
			Syncing        bool
			Restart        template.HTML
			CanQuit        bool
		}{
			PeerID:         myPeerID,
			Meet:           alias.Alias(myPeerID),
			QuickReactions: prefs.QuickReactions(),
			QuickPalette:   domain.QuickPaletteGroups(),
			ReactionGroups: domain.ReactionGroups,
			Network:        networkView(network, false, ""),
			CanQuit:        canQuit,
		}

		if onboarding != nil && onboarding.Active() {
			data.Onboarding = true
			data.JoinLink = onboarding.Link()
		}
		if syncContacts != nil {
			if !syncContacts.Synced() {
				data.Syncing = true
			}
			if data.Onboarding && syncContacts.RestartRequired() {
				data.Restart = template.HTML(htmlpart.RestartScreen()) //nolint:gosec // escaped by htmlpart
			}
		}

		if id, alias, ok := meet.NextIncoming(); ok {
			// htmlpart.MeetRequest escapes the alias with html/template.
			data.Pending = template.HTML(htmlpart.MeetRequest(id, alias)) //nolint:gosec // escaped by htmlpart
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := templates.UI.ExecuteTemplate(w, "layout", data); err != nil {
			_, _ = w.Write([]byte("template error: " + err.Error()))
		}
	}
}

// BootstrapGate reports whether the post-pairing message bootstrap is done.
type BootstrapGate interface {
	BootstrapDone() bool
}

// SyncContactsStatus reports the initial contact sync state to the startup
// gate. A paired device waits for the message bootstrap before redirecting;
// otherwise polling would bypass the final status screen.
func SyncContactsStatus(syncer ContactsSyncer, gates ...BootstrapGate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if syncer != nil && !syncer.Synced() {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			_ = syncer.RequestContacts(ctx)
			cancel()
		}
		gateReady := true
		if len(gates) > 0 && gates[0] != nil {
			gateReady = gates[0].BootstrapDone()
		}
		if syncer != nil && syncer.Synced() {
			if gateReady {
				// Keep the final status readable even when SSE and polling race.
				time.Sleep(onboardingRedirectDelay)
				w.Header().Set("HX-Redirect", "/")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(htmlpart.Status("Step 3. Syncing messages...", "pending"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(htmlpart.Status("Step 2. Syncing contacts...", "pending"))
	}
}
