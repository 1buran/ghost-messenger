package htmlpart

import (
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type botMenuCommand struct {
	Name string
	Arg  string
	Desc string
}

// BotMenu renders the server-side command menu of a bot. oob marks the root for
// an out-of-band swap over the Spec SSE event; the peer selector keeps the
// update from touching another open chat.
func BotMenu(peer types.GhostID, manifest *protocol.GhostBotManifest, oob bool) []byte {
	commands := make([]botMenuCommand, 0, len(manifest.GetCommands()))
	for _, cmd := range manifest.GetCommands() {
		commands = append(commands, botMenuCommand{
			Name: cmd.GetName(),
			Arg:  cmd.GetArg(),
			Desc: cmd.GetDesc(),
		})
	}

	return renderTemplate("bot-menu.html", map[string]any{
		"Peer":     peer,
		"Commands": commands,
		"OOB":      oob,
	})
}
