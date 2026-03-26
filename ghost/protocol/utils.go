package protocol

import (
	"time"

	"github.com/google/uuid"
)

func NewTextMessage(from string, typ GhostMessage_Type, text string) *GhostMessage {
	return &GhostMessage{
		Type:      typ,
		Id:        uuid.NewString(),
		Text:      text,
		Timestamp: time.Now().Unix(),
		SenderId:  from,
	}
}

func NewBlobMessage(from string, typ GhostMessage_Type, data []byte, title string) *GhostMessage {
	return &GhostMessage{
		Type:      typ,
		Id:        uuid.NewString(),
		Blob:      data,
		Timestamp: time.Now().Unix(),
		SenderId:  from,
		Text:      title,
	}
}
