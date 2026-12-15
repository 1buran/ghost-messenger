package handlers

import (
	"net/http"
	"strings"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// SendBot handles both a typed command selected from the server-rendered bot
// menu and ordinary text for a bot contact. Without a /cmd the text is
// delivered as a regular message.
func SendBot(dispatcher *core.Dispatcher, contacts Repo, protocols ProtocolDiscovery) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		to := types.GhostID(r.FormValue("targetID"))
		if !contacts.Saved(to) {
			http.Error(w, "unknown contact", http.StatusBadRequest)
			return
		}
		bot := contacts.Bot(to)
		if !bot && protocols != nil {
			bot = protocols.SupportsBot(contacts.PeerID(to))
		}
		if !bot {
			http.Error(w, "not a bot", http.StatusBadRequest)
			return
		}

		text := r.FormValue("msgText")
		command := strings.TrimSpace(r.FormValue("botCommand"))
		if command == "/" || (command == "" && strings.TrimSpace(text) == "/") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		frame := botFrame(command, text)
		if frame == nil {
			dispatcher.Dispatch(messages.OutgoingText{To: to, Text: text})
			w.WriteHeader(http.StatusNoContent)
			return
		}

		dispatcher.Dispatch(messages.OutgoingBotFrame{To: to, Frame: frame})
		w.WriteHeader(http.StatusNoContent)
	}
}

// botFrame builds the typed frame for a slash command selected in the bot menu.
// The base commands switch on their names; any other command is a CUSTOM frame
// carrying its name and arguments.
func botFrame(command, text string) *protocol.GhostBot {
	cmd := strings.ToLower(strings.TrimSpace(command))
	if !strings.HasPrefix(cmd, "/") {
		return nil
	}

	switch cmd {
	case "/start":
		return &protocol.GhostBot{Type: protocol.GhostBot_START}
	case "/stop":
		return &protocol.GhostBot{Type: protocol.GhostBot_STOP}
	case "/subscribe":
		return &protocol.GhostBot{
			Type:   protocol.GhostBot_SUBSCRIBE,
			Topics: commandTopics(text),
		}
	case "/unsubscribe":
		return &protocol.GhostBot{
			Type:   protocol.GhostBot_UNSUBSCRIBE,
			Topics: commandTopics(text),
		}
	case "/subscriptions":
		return &protocol.GhostBot{Type: protocol.GhostBot_SUBSCRIPTIONS}
	case "/help":
		return &protocol.GhostBot{Type: protocol.GhostBot_HELP}
	case "/update":
		return &protocol.GhostBot{Type: protocol.GhostBot_UPDATE}
	default:
		return &protocol.GhostBot{
			Type: protocol.GhostBot_CUSTOM,
			Command: &protocol.GhostBotCommand{
				Name: cmd,
				Args: commandTopics(text),
			},
		}
	}
}

// commandTopics returns the whitespace-separated arguments after the command.
func commandTopics(text string) []string {
	fields := strings.Fields(text)
	if len(fields) < 2 {
		return nil
	}
	return fields[1:]
}
