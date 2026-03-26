package protocol

import (
	"encoding/binary"
	"io"

	"google.golang.org/protobuf/proto"
)

func Read(r io.Reader) (*GhostMessage, error) {
	// read message prefix - length of message
	lengthBuf := make([]byte, 4)
	if _, err := io.ReadFull(r, lengthBuf); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(lengthBuf)

	// read the message
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}

	// deserialize message
	msg := &GhostMessage{}
	if err := proto.Unmarshal(data, msg); err != nil {
		return nil, err
	}
	return msg, nil
}

func Write(w io.Writer, msg *GhostMessage) (n int, err error) {
	// write message prefix - length of message
	data, err := proto.Marshal(msg)
	lengthBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(lengthBuf, uint32(len(data)))
	if n, err = w.Write(lengthBuf); err != nil {
		return
	}

	// write the message
	n, err = w.Write(data)
	if err != nil {
		return
	}
	return
}
