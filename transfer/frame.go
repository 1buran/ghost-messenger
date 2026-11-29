package transfer

import (
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/protocol"
)

const (
	// maxFrameSize is 8 MiB = 8,388,608 bytes. It bounds one protobuf frame
	// both on write and on read: the reader checks the 4-byte length before
	// reading the body, so a peer cannot force a huge allocation. It leaves
	// room for a maxChunkSize (4 MiB) chunk plus protobuf metadata, and is a
	// per-frame safety bound rather than part of the Window * ChunkSize math.
	maxFrameSize = 8 << 20
	// frameTimeout bounds one frame read or write, including both the length
	// prefix and the body. A chunk on a slow mobile link may take minutes, so
	// the chat stream's 30 second idle timeout is not suitable here.
	frameTimeout = 5 * time.Minute
)

// readFrame reads one length-prefixed protobuf frame and applies the frame's
// read deadline. The shared protocol reader bounds the body by maxFrameSize.
func readFrame(stream network.Stream, msg proto.Message) error {
	_ = stream.SetReadDeadline(time.Now().Add(frameTimeout))
	return protocol.ReadProto(stream, msg, maxFrameSize)
}

// writeFrame writes one length-prefixed protobuf frame and applies the frame's
// write deadline. The shared protocol writer handles short writes.
func writeFrame(stream network.Stream, msg proto.Message) error {
	_ = stream.SetWriteDeadline(time.Now().Add(frameTimeout))
	_, err := protocol.WriteProto(stream, msg, maxFrameSize)
	return err
}
