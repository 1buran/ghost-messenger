package ghost

import (
	"encoding/binary"
	"io"

	"github.com/1buran/ghost-messenger/ghost/protocol"

	"github.com/libp2p/go-libp2p/core/network"
	"google.golang.org/protobuf/proto"
)

func ReceiveMessage(s network.Stream) (*protocol.GhostMessage, error) {
	// note: read message prefix - length of message
	lengthBuf := make([]byte, 4)
	if _, err := io.ReadFull(s, lengthBuf); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(lengthBuf)

	// note: read the message
	data := make([]byte, length)
	if _, err := io.ReadFull(s, data); err != nil {
		return nil, err
	}

	// note: deserialize message
	msg := &protocol.GhostMessage{}
	if err := proto.Unmarshal(data, msg); err != nil {
		return nil, err
	}
	return msg, nil
}
