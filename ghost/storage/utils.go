package storage

import (
	"fmt"
	"math/rand/v2"
	"time"
)

func GenerateEventID() string {
	return fmt.Sprintf("%d-%04x", time.Now().UnixNano(), rand.Uint32()&0xFFFF)
}

func ExtractTsFromEventID(id []byte) []byte {
	if len(id) >= 20 {
		return id[:19]
	}
	return []byte{}
}

// Expect format: prefix and tag with colon ends.
func NewEventID(prefix, tag string) string {
	return prefix + tag + GenerateEventID()
}
