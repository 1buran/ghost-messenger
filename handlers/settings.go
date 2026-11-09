package handlers

import (
	"bytes"
	"net/http"
	"strconv"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/templates"
)

// QuickReactionSettings updates one slot of the quick reaction row.
type QuickReactionSettings interface {
	QuickReactions() []domain.Reaction
	SetQuickReaction(slot int, code string) error
}

// QuickReaction replaces the reaction in one quick-row slot and returns the
// updated row plus out-of-band updates for the other quick rows on the page.
func QuickReaction(settings QuickReactionSettings) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		slot, err := strconv.Atoi(r.FormValue("slot"))
		if err != nil || slot < 0 || slot >= domain.QuickReactionSlots {
			http.Error(w, "invalid quick reaction slot", http.StatusBadRequest)
			return
		}
		code := r.FormValue("code")
		if !domain.IsReactionCode(code) {
			http.Error(w, "invalid reaction", http.StatusBadRequest)
			return
		}

		if err := settings.SetQuickReaction(slot, code); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		reactions := settings.QuickReactions()
		var buf bytes.Buffer
		if err := templates.UI.ExecuteTemplate(&buf, "quick-settings-buttons", reactions); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := templates.UI.ExecuteTemplate(&buf, "quick-buttons-oob", reactions); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(buf.Bytes())
	}
}
