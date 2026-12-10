package protocol

import (
	"time"
	"uuid"

	"github.com/1buran/ghost-messenger/types"
)

// NewMessageID returns a time-ordered UUIDv7 message id.
func NewMessageID() string {
	return uuid.NewV7().String()
}

func NewTextMessage(from types.GhostID, typ GhostMessage_Type, text string) *GhostMessage {
	return &GhostMessage{
		Type:      typ,
		Id:        NewMessageID(),
		Text:      text,
		Timestamp: time.Now().Unix(),
		SenderId:  string(from),
	}
}

func NewBlobMessage(from types.GhostID, typ GhostMessage_Type, data []byte, title string) *GhostMessage {
	return &GhostMessage{
		Type:      typ,
		Id:        NewMessageID(),
		Blob:      data,
		Timestamp: time.Now().Unix(),
		Text:      title,
		SenderId:  string(from),
	}
}

// NewEditMessage builds an EDIT of the message msgID. payload is the marshaled
// replacement body; the target ID travels in text, as it does for DELETE.
func NewEditMessage(from types.GhostID, msgID string, payload []byte) *GhostMessage {
	return NewBlobMessage(from, GhostMessage_EDIT, payload, msgID)
}
