package storage

import (
	"fmt"
	"math/rand/v2"
	"time"
)

func GenerateEventID() string {
	return fmt.Sprintf("%d-%04x", time.Now().UnixNano(), rand.Uint32()&0xFFFF)
}
