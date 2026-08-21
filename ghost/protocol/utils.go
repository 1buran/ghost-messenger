package protocol

import (
	"time"

	"github.com/google/uuid"

	"github.com/1buran/ghost-messenger/ghost/types"
)

func NewTextMessage(from types.GhostID, typ GhostMessage_Type, text string) *GhostMessage {
	return &GhostMessage{
		Type:      typ,
		Id:        uuid.NewString(),
		Text:      text,
		Timestamp: time.Now().Unix(),
		SenderId:  string(from),
	}
}

func NewBlobMessage(from types.GhostID, typ GhostMessage_Type, data []byte, title string) *GhostMessage {
	return &GhostMessage{
		Type:      typ,
		Id:        uuid.NewString(),
		Blob:      data,
		Timestamp: time.Now().Unix(),
		Text:      title,
		SenderId:  string(from),
	}
}
