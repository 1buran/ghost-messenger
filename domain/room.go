package domain

import "strings"

const roomPrefix = "ghost-room-"

// IsRoomName reports whether s is a valid room name: it must start with
// "ghost-room-", be 15..64 bytes long, and contain only [a-zA-Z0-9_-] after
// the prefix.
func IsRoomName(s string) bool {
	if len(s) < 15 || len(s) > 64 {
		return false
	}

	if !strings.HasPrefix(s, roomPrefix) {
		return false
	}

	for _, r := range s[len(roomPrefix):] {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') &&
			(r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}

	return true
}
