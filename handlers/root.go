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

// PendingMeetSource exposes the first pending incoming meet request.
type PendingMeetSource interface {
	NextIncoming() (id types.GhostID, alias string, ok bool)
}

// QuickReactionSource provides the current quick reaction row.
type QuickReactionSource interface {
	QuickReactions() []domain.Reaction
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
	quick QuickReactionSource,
	onboarding OnboardingSource,
	syncContacts ContactsSyncer,
) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		data := struct {
			PeerID         types.GhostID
			Meet           string
			Pending        template.HTML
			QuickReactions []domain.Reaction
			QuickPalette   []domain.ReactionGroup
			ReactionGroups []domain.ReactionGroup
			Onboarding     bool
			JoinLink       string
			Syncing        bool
			Restart        template.HTML
		}{
			PeerID:         myPeerID,
			Meet:           alias.Alias(myPeerID),
			QuickReactions: quick.QuickReactions(),
			QuickPalette:   domain.QuickPaletteGroups(),
			ReactionGroups: domain.ReactionGroups,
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
				data.Restart = template.HTML(htmlpart.ContactsSynced()) //nolint:gosec // escaped by htmlpart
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

// SyncContactsStatus reports the initial contact sync state to the startup
// gate. When the snapshot is applied, HX-Redirect sends the client into the
// application; otherwise the gate keeps polling.
func SyncContactsStatus(syncer ContactsSyncer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if syncer != nil && !syncer.Synced() {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			_ = syncer.RequestContacts(ctx)
			cancel()
		}
		if syncer != nil && syncer.Synced() {
			w.Header().Set("HX-Redirect", "/")
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(htmlpart.Status("Step 2. Syncing contacts...", "pending"))
	}
}
