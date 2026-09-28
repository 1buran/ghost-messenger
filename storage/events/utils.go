package events

import (
	"fmt"
	"math/rand/v2"
	"time"
)

func GenerateID() string {
	return fmt.Sprintf("%d-%04x", time.Now().UnixNano(), rand.Uint32()&0xFFFF) //nolint:gosec // not security-sensitive: only adds uniqueness to event IDs
}

func ExtractTsFromEventID(id []byte) []byte {
	if len(id) >= 20 {
		return id[:19]
	}
	return []byte{}
}

// NewEventID builds an event ID from prefix, tag, and a generated unique suffix.
func NewEventID(prefix, tag string) string {
	return prefix + tag + GenerateID()
}
