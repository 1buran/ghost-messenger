package handlers

import (
	"bytes"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
)

// DeviceStore lists stored device certificates.
type DeviceStore interface {
	LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error
}

// PeerConnections reports whether an account peer has a live connection.
type PeerConnections interface {
	Connected(id types.PeerID) bool
}

// DeviceView is one device row rendered in Settings. ID is the primary
// identifier; Name is shown on the master and is empty on a secondary.
type DeviceView struct {
	ID      types.PeerID
	Name    string
	Desktop bool
	Issued  string
	Master  bool
	Current bool
	Online  bool
}

// SettingsDevices renders the account devices known by this node. The master
// lists every stored account certificate with its device name. A secondary
// shows only the master PeerID: it derives that ID from the account public key
// in its own certificate and does not store the master certificate.
// localDesktop overrides the certificate flag for this device, so a local
// certificate issued before the platform flag still shows the right icon.
// connections reports live account peers; the local device is always online.
func SettingsDevices(
	store DeviceStore,
	accountID types.GhostID,
	local, masterID types.PeerID,
	localDesktop bool,
	connections PeerConnections,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		online := func(types.PeerID) bool { return false }
		if connections != nil {
			online = connections.Connected
		}
		isOnline := func(id types.PeerID) bool { return id == local || online(id) }

		devices := []DeviceView{{ID: masterID, Master: true, Online: isOnline(masterID)}}
		if local == masterID {
			devices = nil
			err := store.LoadDevices(func(id types.PeerID, cert *protocol.GhostDeviceCert) bool {
				body := cert.GetBody()
				if body == nil || body.GetAccountId() != string(accountID) {
					return true
				}
				name := strings.TrimSpace(body.GetDeviceName())
				if name == "" {
					name = "Unknown device"
				}
				var issued string
				if body.GetIssuedAt() > 0 {
					issued = time.Unix(body.GetIssuedAt(), 0).Format(time.DateOnly)
				}
				desktop := body.GetDesktop()
				if id == local {
					desktop = localDesktop
				}
				devices = append(devices, DeviceView{
					ID:      id,
					Name:    name,
					Desktop: desktop,
					Issued:  issued,
					Master:  id == masterID,
					Current: id == local,
					Online:  isOnline(id),
				})
				return true
			})
			if err != nil {
				writeStatus(w, http.StatusInternalServerError, "Failed to load devices", "error")
				return
			}

			sort.SliceStable(devices, func(i, j int) bool {
				if devices[i].Master != devices[j].Master {
					return devices[i].Master
				}
				if devices[i].Current != devices[j].Current {
					return devices[i].Current
				}
				return strings.ToLower(devices[i].Name) < strings.ToLower(devices[j].Name)
			})
		}

		var buf bytes.Buffer
		if err := templates.UI.ExecuteTemplate(&buf, "settings-devices", struct {
			Devices []DeviceView
		}{Devices: devices}); err != nil {
			http.Error(w, "failed to render devices", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	}
}
