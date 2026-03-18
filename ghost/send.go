package ghost

import (
	"context"
	"encoding/binary"
	"time"

	"github.com/1buran/ghost-messenger/ghost/api"

	"github.com/google/uuid"
	"github.com/libp2p/go-libp2p/core/peer"
	"google.golang.org/protobuf/proto"
)

func SendText(text, peerID string) string {
	return send(api.GhostMessage_CHAT, text, peerID)
}

func SendMeet(alias, peerID string) string {
	return send(api.GhostMessage_MEET, alias, peerID)
}

func send(msgType api.GhostMessage_Type, msgText, peerID string) string {
	id, err := peer.Decode(peerID)
	if err != nil {
		return "peer.Decode erorr: " + err.Error()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	s, err := GlobalHost.NewStream(ctx, id, streamID)
	if err != nil {
		return "NewStream error: " + err.Error()
	}
	defer s.Close()

	msg := &api.GhostMessage{
		Type:      msgType,
		Id:        uuid.NewString(),
		Content:   msgText,
		Timestamp: time.Now().Unix(),
		SenderId:  peerID,
	}

	// note: write message prefix - length of message
	data, _ := proto.Marshal(msg)
	lengthBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(lengthBuf, uint32(len(data)))
	if _, err := s.Write(lengthBuf); err != nil {
		return "write error: " + err.Error()
	}

	// note: write the message
	_, err = s.Write(data)
	if err != nil {
		return "write error: " + err.Error()
	}

	return "OK"
}
