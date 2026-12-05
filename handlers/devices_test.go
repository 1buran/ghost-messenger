package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeDeviceStore struct {
	certs map[types.PeerID]*protocol.GhostDeviceCert
	err   error
}

func (f fakeDeviceStore) LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error {
	if f.err != nil {
		return f.err
	}
	for id, cert := range f.certs {
		if !fn(id, cert) {
			break
		}
	}
	return nil
}

type fakeConnections map[types.PeerID]bool

func (f fakeConnections) Connected(id types.PeerID) bool { return f[id] }

func deviceStoreFixture() fakeDeviceStore {
	return fakeDeviceStore{certs: map[types.PeerID]*protocol.GhostDeviceCert{
		"master-peer": {
			Body: &protocol.GhostDevice{
				AccountId:  "account-1",
				DeviceName: "Master Phone",
				IssuedAt:   1,
			},
		},
		"secondary-peer": {
			Body: &protocol.GhostDevice{
				AccountId:  "account-1",
				DeviceName: "Secondary Phone",
				IssuedAt:   2,
			},
		},
		"desktop-peer": {
			Body: &protocol.GhostDevice{
				AccountId:  "account-1",
				DeviceName: "Desktop",
				Desktop:    true,
				IssuedAt:   3,
			},
		},
		"other-peer": {
			Body: &protocol.GhostDevice{
				AccountId:  "account-2",
				DeviceName: "Other Account",
			},
		},
	}}
}

func TestSettingsDevicesForMaster(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/settings/devices", nil)

	connections := fakeConnections{"secondary-peer": true}
	SettingsDevices(deviceStoreFixture(), "account-1", "master-peer", "master-peer", true, connections)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("❌ Content-Type = %q, want text/html", ct)
	}
	for _, want := range []string{
		"master-peer",
		"secondary-peer",
		"desktop-peer",
		"Master Phone",
		"Secondary Phone",
		"Desktop",
		">Master</span>",
		"This device",
		`title="Revoke is not implemented yet"`,
		`data-lucide="monitor"`,
		`data-lucide="tablet-smartphone"`,
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body does not contain %q: %s", want, rr.Body.String())
		}
	}
	for _, unwanted := range []string{"other-peer", "Other Account"} {
		if strings.Contains(rr.Body.String(), unwanted) {
			t.Fatalf("❌ body contains %q: %s", unwanted, rr.Body.String())
		}
	}
	if strings.Index(rr.Body.String(), "master-peer") > strings.Index(rr.Body.String(), "secondary-peer") {
		t.Fatalf("❌ master is not rendered first: %s", rr.Body.String())
	}
	if got := strings.Count(rr.Body.String(), `title="Online"`); got != 2 {
		t.Fatalf("❌ online device icons = %d, want 2: %s", got, rr.Body.String())
	}
	if got := strings.Count(rr.Body.String(), `title="Offline"`); got != 1 {
		t.Fatalf("❌ offline device icons = %d, want 1: %s", got, rr.Body.String())
	}
}

func TestSettingsDevicesForSecondary(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/settings/devices", nil)

	// A secondary renders the master row from the IDs alone and never lists
	// the master's full device roster.
	store := fakeDeviceStore{err: errors.New("device list must not be loaded")}
	connections := fakeConnections{"master-peer": true}
	SettingsDevices(store, "account-1", "secondary-peer", "master-peer", false, connections)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	for _, want := range []string{
		"master-peer", ">Master</span>", `data-lucide="tablet-smartphone"`,
		`title="Online"`,
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body does not contain %q: %s", want, rr.Body.String())
		}
	}
	for _, unwanted := range []string{"Master Phone", "Secondary Phone", "secondary-peer", "This device", "Issued", "Other Account"} {
		if strings.Contains(rr.Body.String(), unwanted) {
			t.Fatalf("❌ body contains %q: %s", unwanted, rr.Body.String())
		}
	}
}

func TestSettingsDevicesReportsLoadFailure(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/settings/devices", nil)

	SettingsDevices(fakeDeviceStore{err: errors.New("storage failed")}, "account-1", "peer", "peer", true, nil)(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
	for _, want := range []string{"Failed to load devices", `class="input-error"`} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body = %q, want it to contain %q", rr.Body.String(), want)
		}
	}
}

func TestSettingsDevicesRejectsPost(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/devices", nil)

	SettingsDevices(fakeDeviceStore{}, "account-1", "peer", "peer", true, nil)(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}
