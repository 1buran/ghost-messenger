package ghost

import (
	"time"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/types"
)

// syncedStateNotifier sends synced mutations of already rendered rows to the
// open UI with the same OOB frames used by direct transport events. New
// messages are deliberately not part of this interface: they append history
// through Sync-Messages/history-updates. The adapter is wired in the
// composition root, so the projection handler does not know the UI.
type syncedStateNotifier struct {
	bus    *sse.Bus
	roster *contacts.Service
}

func (n syncedStateNotifier) SyncedEdit(peer types.GhostID, message messages.Message) {
	n.bus.NotifyEdited(message, n.alias(peer))
}

func (n syncedStateNotifier) SyncedDelete(peer types.GhostID, messageID string, ts time.Time, outgoing bool) {
	n.bus.NotifyDeleted(messageID, peer, n.alias(peer), ts, outgoing)
}

func (n syncedStateNotifier) alias(peer types.GhostID) string {
	if alias := n.roster.Alias(peer); alias != "" {
		return alias
	}
	return string(peer)
}

func (n syncedStateNotifier) SyncedReaction(_ types.GhostID, messageID, from, code string) {
	n.bus.NotifyReaction(messageID, from, code)
}

func (n syncedStateNotifier) SyncedReactionDelete(_ types.GhostID, messageID, from string) {
	n.bus.NotifyReactionDelete(messageID, from)
}

func (n syncedStateNotifier) SyncedAck(messageID string) {
	n.bus.NotifyAck(messageID)
}
