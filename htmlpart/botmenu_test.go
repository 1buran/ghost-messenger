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
			{Name: "/ban", Desc: "ban a user", Type: protocol.GhostBot_CUSTOM, Access: protocol.GhostBotManifest_ADMIN},
			{Name: "/ping", Arg: "text", Desc: "ping", Type: protocol.GhostBot_CUSTOM},
		},
	}

	menu := BotMenu("peer-1", manifest, false)
	for _, want := range []string{
		`id="bot-menu"`,
		`data-peer="peer-1"`,
		`data-command="/start"`,
		`data-command="/ping"`,
		`data-command="/ban"`,
		`data-arg="text"`,
		`data-admin="true"`,
		`ADMIN COMMANDS`,
		`gi-shield-cog-corner`,
		`text-red-400`,
		`text-red-400/80`,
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
	if got := bytes.Count(menu, []byte(`data-admin="true"`)); got != 1 {
		t.Fatalf("❌ admin commands marked %d times, want 1:\n%s", got, menu)
	}

	// Admin commands go last, after the regular ones and their separator.
	startPos := bytes.Index(menu, []byte(`data-command="/start"`))
	pingPos := bytes.Index(menu, []byte(`data-command="/ping"`))
	sepPos := bytes.Index(menu, []byte(`ADMIN COMMANDS`))
	banPos := bytes.Index(menu, []byte(`data-command="/ban"`))
	if startPos < 0 || pingPos < 0 || sepPos < 0 || banPos < 0 ||
		(startPos >= pingPos || pingPos >= sepPos || sepPos >= banPos) {
		t.Fatalf("❌ admin command is not grouped at the end:\n%s", menu)
	}

	// The shield icon follows the command name and precedes its description.
	banNamePos := bytes.Index(menu[banPos:], []byte(`>/ban<`))
	iconPos := bytes.Index(menu[banPos:], []byte(`gi-shield-cog-corner`))
	descPos := bytes.Index(menu[banPos:], []byte(`ban a user`))
	if banNamePos < 0 || iconPos < 0 || descPos < 0 || (banNamePos >= iconPos || iconPos >= descPos) {
		t.Fatalf("❌ shield icon is not between the command and its description:\n%s", menu)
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
	if bytes.Contains(start, []byte("ADMIN COMMANDS")) || bytes.Contains(empty, []byte("ADMIN COMMANDS")) {
		t.Fatal("❌ a menu without admin commands carries the admin separator")
	}
}
