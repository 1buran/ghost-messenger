package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/domain"
)

type fakeQuickReactions struct {
	reactions  []domain.Reaction
	slot       int
	code       string
	err        error
	set        bool
	network    domain.Network
	networkErr error
	networkSet bool
}

func newFakeQuickReactions() *fakeQuickReactions {
	return &fakeQuickReactions{
		reactions: slices.Clone(domain.QuickReactions),
		network: domain.Network{
			NATPortMap: true,
			PortStart:  4000,
			PortCount:  100,
		},
	}
}

func (f *fakeQuickReactions) QuickReactions() []domain.Reaction {
	return f.reactions
}

func (f *fakeQuickReactions) Network() domain.Network {
	return f.network
}

func (f *fakeQuickReactions) SetNetwork(network domain.Network) error {
	f.networkSet = true
	if f.networkErr != nil {
		return f.networkErr
	}
	f.network = network
	return nil
}

func (f *fakeQuickReactions) SetQuickReaction(slot int, code string) error {
	f.set, f.slot, f.code = true, slot, code
	if f.err != nil {
		return f.err
	}
	reaction, ok := domain.ReactionByCode(code)
	if !ok || slot < 0 || slot >= len(f.reactions) {
		return nil
	}
	f.reactions[slot] = reaction
	return nil
}

func TestQuickReactionUpdatesSlot(t *testing.T) {
	t.Parallel()

	quick := newFakeQuickReactions()
	form := url.Values{"slot": {"0"}, "code": {"joy"}}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/quick", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	QuickReaction(quick)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200: %s", rr.Code, rr.Body.String())
	}
	if !quick.set || quick.slot != 0 || quick.code != "joy" {
		t.Fatalf("❌ SetQuickReaction(%d, %q), want (0, joy)", quick.slot, quick.code)
	}
	for _, want := range []string{"openQuickPicker(0)", "😂", `id="msg-menu-quick"`, `hx-swap-oob="innerHTML"`, `id="reaction-quick"`} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ response does not contain %q: %s", want, rr.Body.String())
		}
	}
}

func TestQuickReactionRejectsInvalid(t *testing.T) {
	t.Parallel()

	tests := map[string]url.Values{
		"bad slot":  {"slot": {"x"}, "code": {"joy"}},
		"out range": {"slot": {"8"}, "code": {"joy"}},
		"bad code":  {"slot": {"0"}, "code": {"retired"}},
	}
	for name, form := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			quick := newFakeQuickReactions()
			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/quick", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rr := httptest.NewRecorder()

			QuickReaction(quick)(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("❌ status = %d, want 400", rr.Code)
			}
			if quick.set {
				t.Fatal("❌ SetQuickReaction was called for an invalid request")
			}
		})
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/settings/quick", nil)
	rr := httptest.NewRecorder()
	QuickReaction(newFakeQuickReactions())(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ GET status = %d, want 405", rr.Code)
	}
}

func TestQuickReactionStoreError(t *testing.T) {
	t.Parallel()

	quick := newFakeQuickReactions()
	quick.err = errors.New("boom")
	form := url.Values{"slot": {"0"}, "code": {"joy"}}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/quick", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	QuickReaction(quick)(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want 500", rr.Code)
	}
}

func TestNetworkSettingSavesAndAsksRestart(t *testing.T) {
	t.Parallel()

	quick := newFakeQuickReactions()
	relayID := "12D3KooWPnrhmvSRJDP5U8geDBiSRYFzXH7PNrhLsTSXR8tcbhP8"
	relayLines := []string{
		"/dns4/frank.jo3.org/tcp/4001/p2p/" + relayID,
		"/dns4/frank.jo3.org/udp/4001/quic-v1/p2p/" + relayID,
		"/dns4/frank.jo3.org/tcp/8443/tls/ws/p2p/" + relayID,
	}
	relayMap := map[string][]string{
		relayID: {
			"/dns4/frank.jo3.org/tcp/4001",
			"/dns4/frank.jo3.org/udp/4001/quic-v1",
			"/dns4/frank.jo3.org/tcp/8443/tls/ws",
		},
	}
	form := url.Values{
		"ipv6":         {"1"},
		"nat_port_map": {"1"},
		"port_start":   {"4100"},
		"port_count":   {"200"},
		"relay":        {strings.Join(relayLines, "\n")},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/network", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	parsedRaw := ""
	NetworkSetting(quick, func(raw string) (map[string][]string, error) {
		parsedRaw = raw
		return relayMap, nil
	})(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200: %s", rr.Code, rr.Body.String())
	}
	if parsedRaw != strings.Join(relayLines, "\n") {
		t.Fatalf("❌ parser received %q, want %q", parsedRaw, strings.Join(relayLines, "\n"))
	}
	want := domain.Network{
		IPv6Enabled: true,
		NATPortMap:  true,
		PortStart:   4100,
		PortCount:   200,
		Relays:      relayMap,
	}
	if !quick.networkSet || !quick.network.Equal(want) {
		t.Fatalf("❌ network setting = (%+v, set %v), want %+v", quick.network, quick.networkSet, want)
	}
	for _, want := range append([]string{
		`hx-post="/settings/network"`,
		`name="ipv6"`,
		`name="nat_port_map"`,
		`class="ghost-checkbox"`,
		`name="port_start"`,
		`value="4100"`,
		`name="port_count"`,
		`value="200"`,
		"4100–4299",
		`name="relay"`,
		`$refs.relayDialog.showModal()`,
		"checked",
		"Quit and start Ghost Messenger again to apply these settings.",
	}, relayLines...) {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ response does not contain %q: %s", want, rr.Body.String())
		}
	}

	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/network", strings.NewReader("port_start=4000&port_count=100"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr = httptest.NewRecorder()
	NetworkSetting(quick, func(string) (map[string][]string, error) { return nil, nil })(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ unchecked status = %d, want 200: %s", rr.Code, rr.Body.String())
	}
	want = domain.Network{PortStart: 4000, PortCount: 100}
	if !quick.network.Equal(want) {
		t.Fatalf("❌ unchecked network setting = %+v, want %+v", quick.network, want)
	}
	if strings.Contains(rr.Body.String(), "checked") {
		t.Fatalf("❌ unchecked response still renders checked: %s", rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "Not set") {
		t.Fatalf("❌ unchecked response does not render the empty relay state: %s", rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "Quit and start Ghost Messenger again to apply these settings.") {
		t.Fatalf("❌ unchecked response does not ask for a restart: %s", rr.Body.String())
	}
}

func TestNetworkSettingRejectsInvalid(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/settings/network", nil)
	rr := httptest.NewRecorder()
	NetworkSetting(newFakeQuickReactions(), nil)(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ GET status = %d, want 405", rr.Code)
	}

	tests := map[string]url.Values{
		"missing":        {},
		"bad start":      {"port_start": {"x"}, "port_count": {"100"}},
		"bad count":      {"port_start": {"4000"}, "port_count": {"x"}},
		"privileged":     {"port_start": {"80"}, "port_count": {"100"}},
		"too few":        {"port_start": {"4000"}, "port_count": {"0"}},
		"too many":       {"port_start": {"4000"}, "port_count": {"1001"}},
		"range end":      {"port_start": {"65000"}, "port_count": {"1000"}},
		"start too high": {"port_start": {"70000"}, "port_count": {"100"}},
	}
	for name, form := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			quick := newFakeQuickReactions()
			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/network", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rr := httptest.NewRecorder()

			NetworkSetting(quick, nil)(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("❌ status = %d, want 400", rr.Code)
			}
			if quick.networkSet {
				t.Fatal("❌ SetNetwork was called for an invalid request")
			}
		})
	}

	t.Run("invalid relay", func(t *testing.T) {
		t.Parallel()

		quick := newFakeQuickReactions()
		form := url.Values{
			"port_start": {"4000"},
			"port_count": {"100"},
			"relay":      {"not-a-relay"},
		}
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/network", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rr := httptest.NewRecorder()

		NetworkSetting(quick, func(string) (map[string][]string, error) {
			return nil, errors.New("invalid relay")
		})(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("❌ invalid relay status = %d, want 400", rr.Code)
		}
		if quick.networkSet {
			t.Fatal("❌ SetNetwork was called for an invalid relay")
		}
		for _, want := range []string{`name="relay"`, "not-a-relay", "invalid relay"} {
			if !strings.Contains(rr.Body.String(), want) {
				t.Fatalf("❌ invalid relay response does not contain %q: %s", want, rr.Body.String())
			}
		}
	})
}

func TestNetworkSettingStoreError(t *testing.T) {
	t.Parallel()

	quick := newFakeQuickReactions()
	quick.networkErr = errors.New("boom")
	form := url.Values{
		"ipv6":       {"1"},
		"port_start": {"4000"},
		"port_count": {"100"},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/settings/network", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	NetworkSetting(quick, nil)(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want 500", rr.Code)
	}
}
