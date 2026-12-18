package handlers

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/templates"
)

// NetworkView is the settings fragment state for the network form.
type NetworkView struct {
	IPv6Enabled  bool
	NATPortMap   bool
	PortStart    int
	PortCount    int
	PortEnd      int
	Relay        string
	RelayLines   []string
	Restart      bool
	Error        string
	MinPort      int
	MaxPort      int
	MaxPortCount int
}

// NetworkSettings reads and saves the node network preferences.
type NetworkSettings interface {
	Network() domain.Network
	SetNetwork(domain.Network) error
}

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

// NetworkSetting saves the network preferences and returns the settings
// fragment. When any value changed, the fragment asks the user to restart the
// messenger so the node can apply the new settings. parseRelays validates and
// groups the relay multiaddrs before they are saved.
func NetworkSetting(settings NetworkSettings, parseRelays func(string) (map[string][]string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		current := settings.Network()
		next := current
		next.IPv6Enabled = r.Form.Has("ipv6")
		next.NATPortMap = r.Form.Has("nat_port_map")

		rawRelay := r.FormValue("relay")
		var relays map[string][]string
		if parseRelays != nil {
			var err error
			relays, err = parseRelays(rawRelay)
			if err != nil {
				view := networkView(next, false, err.Error())
				view.Relay = strings.TrimSpace(rawRelay)
				view.RelayLines = strings.Fields(rawRelay)
				renderNetwork(w, http.StatusBadRequest, view)
				return
			}
		}
		next.Relays = relays

		portStart, err := strconv.Atoi(r.FormValue("port_start"))
		if err != nil {
			renderNetwork(w, http.StatusBadRequest,
				networkView(next, false, "port start must be a number"))
			return
		}
		portCount, err := strconv.Atoi(r.FormValue("port_count"))
		if err != nil {
			renderNetwork(w, http.StatusBadRequest,
				networkView(next, false, "port count must be a number"))
			return
		}
		next.PortStart, next.PortCount = portStart, portCount
		if err := domain.ValidateNetwork(next); err != nil {
			renderNetwork(w, http.StatusBadRequest, networkView(next, false, err.Error()))
			return
		}

		changed := !current.Equal(next)
		if changed {
			if err := settings.SetNetwork(next); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		renderNetwork(w, http.StatusOK, networkView(next, changed, ""))
	}
}

func networkView(network domain.Network, restart bool, errMsg string) NetworkView {
	lines := network.RelayLines()
	return NetworkView{
		IPv6Enabled:  network.IPv6Enabled,
		NATPortMap:   network.NATPortMap,
		PortStart:    network.PortStart,
		PortCount:    network.PortCount,
		PortEnd:      network.PortEnd(),
		Relay:        strings.Join(lines, "\n"),
		RelayLines:   lines,
		Restart:      restart,
		Error:        errMsg,
		MinPort:      domain.MinPort,
		MaxPort:      domain.MaxPort,
		MaxPortCount: domain.MaxPortCount,
	}
}

func renderNetwork(w http.ResponseWriter, status int, view NetworkView) {
	var buf bytes.Buffer
	if err := templates.UI.ExecuteTemplate(&buf, "settings-network", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
