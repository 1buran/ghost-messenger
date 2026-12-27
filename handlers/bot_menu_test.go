package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeBotMenuSource map[types.GhostID][]byte

func (f fakeBotMenuSource) Alias(id types.GhostID) string       { return "ghost-" + string(id) }
func (f fakeBotMenuSource) Saved(types.GhostID) bool            { return false }
func (f fakeBotMenuSource) LoadBotSpec(id types.GhostID) []byte { return f[id] }
func (f fakeBotMenuSource) Bot(types.GhostID) bool              { return false }
func (f fakeBotMenuSource) PeerID(id types.GhostID) types.PeerID {
	return types.PeerID("node-" + string(id))
}

type fakeStoredBotSource struct{ fakeBotMenuSource }

func (fakeStoredBotSource) Bot(types.GhostID) bool { return true }

type fakeBotProtocol map[types.PeerID]bool

func (f fakeBotProtocol) SupportsBot(node types.PeerID) bool { return f[node] }

func TestBotMenuRendersStoredManifest(t *testing.T) {
	t.Parallel()

	spec, err := protocol.MarshalBotManifest(&protocol.GhostBotManifest{
		Commands: []*protocol.GhostBotManifest_Command{
			{Name: "/start", Desc: "start the bot", Type: protocol.GhostBot_START},
			{
				Name:   "/ban",
				Desc:   "ban a user",
				Type:   protocol.GhostBot_CUSTOM,
				Access: protocol.GhostBotManifest_ADMIN,
			},
		},
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/bot-menu?peer=peer-1",
		nil,
	)
	BotMenu(fakeBotMenuSource{"peer-1": spec}, fakeBotProtocol{"node-peer-1": true})(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("❌ Content-Type = %q", got)
	}
	body := rr.Body.String()
	if !strings.Contains(body, `data-command="/start"`) {
		t.Fatalf("❌ menu body = %s", body)
	}
	if !strings.Contains(body, `data-admin="true"`) || !strings.Contains(body, `gi-shield-cog-corner`) {
		t.Fatalf("❌ admin command is not marked in the menu body = %s", body)
	}
	if !strings.Contains(body, `ADMIN COMMANDS`) {
		t.Fatalf("❌ admin command separator is missing in the menu body = %s", body)
	}
	if strings.Contains(body, "hx-swap-oob") {
		t.Fatalf("❌ inline menu carries hx-swap-oob: %s", body)
	}
	if strings.Contains(body, "x-init") {
		t.Fatalf("❌ stored manifest menu opens automatically: %s", body)
	}
}

func TestBotMenuRendersEmptyMenuWithoutSpec(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/bot-menu?peer=peer-1",
		nil,
	)
	BotMenu(fakeBotMenuSource{}, fakeBotProtocol{})(rr, req)

	body := rr.Body.String()
	if !strings.Contains(body, `id="bot-menu"`) || !strings.Contains(body, `class="hidden"`) {
		t.Fatalf("❌ empty menu body = %s", body)
	}
	if strings.Contains(body, "x-init") {
		t.Fatalf("❌ empty menu opens automatically: %s", body)
	}
}

func TestBotMenuRendersStartForProtocolBot(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/bot-menu?peer=peer-1",
		nil,
	)
	BotMenu(fakeBotMenuSource{}, fakeBotProtocol{"node-peer-1": true})(rr, req)

	body := rr.Body.String()
	if !strings.Contains(body, `data-command="/start"`) {
		t.Fatalf("❌ bot menu body = %s, want /start", body)
	}
	if !strings.Contains(body, `x-init="if (peer.isBot) showCommands = true"`) {
		t.Fatalf("❌ start menu must open automatically: %s", body)
	}
	if strings.Contains(body, `class="hidden"`) || strings.Contains(body, "hx-swap-oob") {
		t.Fatalf("❌ bot menu must be visible and inline: %s", body)
	}
}

func TestBotMenuRendersStartForStoredBot(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/bot-menu?peer=peer-1",
		nil,
	)
	BotMenu(fakeStoredBotSource{}, fakeBotProtocol{})(rr, req)

	body := rr.Body.String()
	if !strings.Contains(body, `data-command="/start"`) ||
		!strings.Contains(body, `x-init="if (peer.isBot) showCommands = true"`) ||
		strings.Contains(body, `class="hidden"`) {
		t.Fatalf("❌ stored bot menu body = %s, want auto-opened /start", body)
	}
}
