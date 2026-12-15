package htmlpart

import (
	"bytes"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
)

func TestBotMenu(t *testing.T) {
	t.Parallel()

	manifest := &protocol.GhostBotManifest{
		Commands: []*protocol.GhostBotManifest_Command{
			{Name: "/start", Desc: "start the bot", Type: protocol.GhostBot_START},
			{Name: "/ping", Arg: "text", Desc: "ping", Type: protocol.GhostBot_CUSTOM},
		},
	}

	menu := BotMenu("peer-1", manifest, false)
	for _, want := range []string{
		`id="bot-menu"`,
		`data-peer="peer-1"`,
		`data-command="/start"`,
		`data-command="/ping"`,
		`data-arg="text"`,
		`x-show="peer.isBot && showCommands && botMenuMatched($el)"`,
		`x-show="commandMatches($el.dataset.command)"`,
		`:class="{ 'command-selected': commandSelected === $el.dataset.command }"`,
		`@mousemove="commandSelected = $el.dataset.command"`,
		`@click="selectCommand($event)"`,
	} {
		if !bytes.Contains(menu, []byte(want)) {
			t.Errorf("❌ menu is missing %q:\n%s", want, menu)
		}
	}
	if bytes.Contains(menu, []byte("hx-swap-oob")) {
		t.Fatalf("❌ inline menu carries hx-swap-oob:\n%s", menu)
	}
	if bytes.Contains(menu, []byte("x-init")) {
		t.Fatalf("❌ stored manifest menu opens automatically:\n%s", menu)
	}

	oob := BotMenu("peer-1", manifest, true)
	if !bytes.Contains(oob, []byte(`hx-swap-oob="outerHTML:#bot-menu[data-peer='peer-1']"`)) {
		t.Fatalf("❌ OOB menu is missing the peer selector:\n%s", oob)
	}

	empty := BotMenu("peer-1", nil, true)
	if !bytes.Contains(empty, []byte(`id="bot-menu"`)) ||
		!bytes.Contains(empty, []byte(`class="hidden"`)) ||
		!bytes.Contains(empty, []byte(`hx-swap-oob="outerHTML:#bot-menu[data-peer='peer-1']"`)) {
		t.Fatalf("❌ empty OOB menu = %s", empty)
	}

	start := BotMenuStart("peer-1")
	for _, want := range []string{
		`id="bot-menu"`,
		`data-peer="peer-1"`,
		`data-command="/start"`,
		`x-show="peer.isBot && showCommands && botMenuMatched($el)"`,
		`x-show="commandMatches($el.dataset.command)"`,
		`:class="{ 'command-selected': commandSelected === $el.dataset.command }"`,
		`x-init="if (peer.isBot) showCommands = true"`,
	} {
		if !bytes.Contains(start, []byte(want)) {
			t.Errorf("❌ start menu is missing %q:\n%s", want, start)
		}
	}
	if bytes.Contains(start, []byte(`class="hidden"`)) || bytes.Contains(start, []byte("hx-swap-oob")) {
		t.Fatalf("❌ start menu must be visible and inline:\n%s", start)
	}
}
