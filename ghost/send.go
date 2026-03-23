package ghost

import (
	"context"
	"encoding/binary"
	"time"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"

	"github.com/google/uuid"
	"github.com/libp2p/go-libp2p/core/peer"
	"google.golang.org/protobuf/proto"
)

func SendText(text, to string) bool {
	return send(protocol.GhostMessage_CHAT, text, to)
}

func SendMeet(alias, to string) bool {
	return send(protocol.GhostMessage_MEET, alias, to)
}

func send(msgType protocol.GhostMessage_Type, msgText, to string) bool {
	id, err := peer.Decode(to)
	if err != nil {
		sse.NotifyAboutError("[sendMsg] peer decode error: " + err.Error())
		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	s, err := GlobalHost.NewStream(ctx, id, streamID)
	if err != nil {
		sse.NotifyAboutError("[sendMsg] open strem error: " + err.Error())
		sse.NotifyAboutAlert("open stream to user failed, it seems user is offline, please try again later...")
		return false
	}
	defer s.Close()

	msg := &protocol.GhostMessage{
		Type:      msgType,
		Id:        uuid.NewString(),
		Content:   msgText,
		Timestamp: time.Now().Unix(),
		SenderId:  MyPeerID,
	}

	// note: write message prefix - length of message
	data, _ := proto.Marshal(msg)
	lengthBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(lengthBuf, uint32(len(data)))
	if _, err := s.Write(lengthBuf); err != nil {
		sse.NotifyAboutError("[sendMsg] write error: " + err.Error())
		sse.NotifyAboutAlert("send message failed")
		return false
	}

	// note: write the message
	_, err = s.Write(data)
	if err != nil {
		sse.NotifyAboutError("[sendMsg] write error: " + err.Error())
		sse.NotifyAboutAlert("send message failed")
		return false
	}

	// todo: add message confirmation checkmark (message send successfull)
	return true
}
