package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// Repo is the contact repository the bot-aware handlers read.
type Repo interface {
	Alias(id types.GhostID) string
	Saved(id types.GhostID) bool
	Bot(id types.GhostID) bool
	PeerID(id types.GhostID) types.PeerID
	LoadBotSpec(id types.GhostID) []byte
}

// ProtocolDiscovery reports whether a node serves the typed bot protocol.
type ProtocolDiscovery interface {
	SupportsBot(node types.PeerID) bool
}

// peerIsBot reports whether a contact is marked as a bot or its node serves
// the typed bot protocol in the local peerstore.
func peerIsBot(peer types.GhostID, roster Repo, protocols ProtocolDiscovery) bool {
	if roster.Bot(peer) {
		return true
	}
	return protocols != nil && protocols.SupportsBot(roster.PeerID(peer))
}

// BotMenu renders the command menu of a peer as an HTML fragment for the
// composer. It is loaded when a chat opens and the Spec SSE event swaps the
// same fragment out of band. Until a manifest arrives, a bot gets a menu with
// the single /start command.
func BotMenu(roster Repo, protocols ProtocolDiscovery) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		peer := types.GhostID(r.URL.Query().Get("peer"))
		manifest, err := protocol.UnmarshalBotManifest(roster.LoadBotSpec(peer))
		if err != nil {
			manifest = nil
			if peerIsBot(peer, roster, protocols) {
				manifest = startMenu()
			}
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(htmlpart.BotMenu(peer, manifest, false)) //nolint:gosec // escaped by htmlpart
	}
}

// startMenu is the menu of a bot before its manifest arrives: the single
// command that starts a conversation with it.
func startMenu() *protocol.GhostBotManifest {
	return &protocol.GhostBotManifest{
		Commands: []*protocol.GhostBotManifest_Command{
			{Name: "/start", Desc: "start the bot", Type: protocol.GhostBot_START},
		},
	}
}
