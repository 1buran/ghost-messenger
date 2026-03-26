package protocol

import (
	"time"

	"github.com/google/uuid"
)

func NewMessage(from string, typ GhostMessage_Type, text string) *GhostMessage {
	return &GhostMessage{
		Type:      typ,
		Id:        uuid.NewString(),
		Content:   text,
		Timestamp: time.Now().Unix(),
		SenderId:  from,
	}
}
