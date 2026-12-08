package domain

import (
	"strings"

	"github.com/1buran/ghost-messenger/types"
)

// DirectChatID returns the canonical sync identity of a direct conversation.
// Both participants compute the same value regardless of their local peer ID.
func DirectChatID(a, b types.GhostID) types.GhostID {
	if a == "" || b == "" || a == b {
		return ""
	}
	if a > b {
		a, b = b, a
	}
	return types.GhostID(string(a) + ":" + string(b))
}

// DirectChatAccounts returns the two account IDs of a canonical direct chat.
func DirectChatAccounts(chat types.GhostID) (types.GhostID, types.GhostID, bool) {
	a, b, ok := strings.Cut(string(chat), ":")
	if !ok || a == "" || b == "" || strings.Contains(b, ":") || a >= b {
		return "", "", false
	}
	return types.GhostID(a), types.GhostID(b), true
}
