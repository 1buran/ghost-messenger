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

func SendText(text, to string) (msgID string) {
	return send(protocol.GhostMessage_CHAT, text, to)
}

func SendMeet(alias, to string) (msgID string) {
	return send(protocol.GhostMessage_MEET, alias, to)
}

func send(msgType protocol.GhostMessage_Type, msgText, to string) (msgID string) {
	id, err := peer.Decode(to)
	if err != nil {
		sse.NotifyAboutError("[sendMsg] peer decode error: " + err.Error())
		sse.NotifyAboutAlert("send message error: malformed peer address")
		return ""
	}

	msg := &protocol.GhostMessage{
		Type:      msgType,
		Id:        uuid.NewString(),
		Content:   msgText,
		Timestamp: time.Now().Unix(),
		SenderId:  MyPeerID,
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		s, err := GlobalHost.NewStream(ctx, id, streamID)
		if err != nil {
			sse.NotifyAboutError("[sendMsg] open strem error: " + err.Error())
			sse.NotifyAboutAlert("open stream to user failed, it seems user is offline, please try again later...")
			return
		}
		defer s.Close()

		// note: write message prefix - length of message
		data, _ := proto.Marshal(msg)
		lengthBuf := make([]byte, 4)
		binary.BigEndian.PutUint32(lengthBuf, uint32(len(data)))
		if _, err := s.Write(lengthBuf); err != nil {
			sse.NotifyAboutError("[sendMsg] write error: " + err.Error())
			sse.NotifyAboutAlert("send message failed")
			return
		}

		// note: write the message
		_, err = s.Write(data)
		if err != nil {
			sse.NotifyAboutError("[sendMsg] write error: " + err.Error())
			sse.NotifyAboutAlert("send message failed")
			return
		}
		sse.NotifyAboutAck(msg.Id)
	}()

	return msg.Id
}
