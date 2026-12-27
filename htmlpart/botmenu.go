package htmlpart

import (
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type botMenuCommand struct {
	Name  string
	Arg   string
	Desc  string
	Admin bool
}

// BotMenu renders the server-side command menu of a bot. oob marks the root for
// an out-of-band swap over the Spec SSE event; the peer selector keeps the
// update from touching another open chat. Admin commands are grouped after the
// regular ones under their separator.
func BotMenu(peer types.GhostID, manifest *protocol.GhostBotManifest, oob bool) []byte {
	commands := make([]botMenuCommand, 0, len(manifest.GetCommands()))
	for _, cmd := range manifest.GetCommands() {
		commands = append(commands, botMenuCommand{
			Name:  cmd.GetName(),
			Arg:   cmd.GetArg(),
			Desc:  cmd.GetDesc(),
			Admin: cmd.GetAccess() == protocol.GhostBotManifest_ADMIN,
		})
	}

	return renderBotMenu(peer, commands, oob, false)
}

// BotMenuStart renders the menu of a bot before its manifest arrives: the
// single /start command, opened automatically when the chat is entered so the
// client suggests starting the bot. A manifest menu stays closed until asked.
func BotMenuStart(peer types.GhostID) []byte {
	return renderBotMenu(peer, []botMenuCommand{
		{Name: "/start", Desc: "start the bot"},
	}, false, true)
}

func renderBotMenu(peer types.GhostID, commands []botMenuCommand, oob, start bool) []byte {
	regular := make([]botMenuCommand, 0, len(commands))
	admin := make([]botMenuCommand, 0, len(commands))
	for _, cmd := range commands {
		if cmd.Admin {
			admin = append(admin, cmd)
			continue
		}
		regular = append(regular, cmd)
	}

	return renderTemplate("bot-menu.html", map[string]any{
		"Peer":          peer,
		"Commands":      regular,
		"AdminCommands": admin,
		"OOB":           oob,
		"Start":         start,
	})
}
