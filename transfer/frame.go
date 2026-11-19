package transfer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/network"
)

const (
	// maxFrameSize is 8 MiB = 8,388,608 bytes. It bounds one protobuf frame
	// both on write and on read: the reader checks the 4-byte length before
	// allocating the body, so a peer cannot force a huge allocation. It leaves
	// room for a maxChunkSize (4 MiB) chunk plus protobuf metadata, and is a
	// per-frame safety bound rather than part of the Window * ChunkSize math.
	maxFrameSize = 8 << 20
	// frameTimeout bounds one frame read or write, including both the length
	// prefix and the body. A chunk on a slow mobile link may take minutes, so
	// the chat stream's 30 second idle timeout is not suitable here.
	frameTimeout = 5 * time.Minute
)

var (
	errFrameTooLarge = errors.New("frame too large")
	errShortWrite    = errors.New("short frame write")
)

// readFrame reads one length-prefixed protobuf frame and applies the read
// deadline of the frame. The prefix is a 4-byte big-endian uint32. io.ReadFull
// handles partial reads, a zero-length body is valid at the framing layer, and
// the body is allocated only after the length is checked against maxFrameSize.
func readFrame(stream network.Stream, msg proto.Message) error {
	_ = stream.SetReadDeadline(time.Now().Add(frameTimeout))

	// Four bytes hold a uint32 length (up to ~4 GiB), far above maxFrameSize.
	var lenBuf [4]byte
	if _, err := io.ReadFull(stream, lenBuf[:]); err != nil {
		return err
	}

	size := binary.BigEndian.Uint32(lenBuf[:])
	if size > maxFrameSize {
		return fmt.Errorf("%w: %d bytes", errFrameTooLarge, size)
	}

	data := make([]byte, size)
	if _, err := io.ReadFull(stream, data); err != nil {
		return err
	}
	if err := proto.Unmarshal(data, msg); err != nil {
		return fmt.Errorf("failed to unmarshal frame: %w", err)
	}
	return nil
}

// writeFrame writes one length-prefixed protobuf frame and applies the write
// deadline of the frame. The prefix is a 4-byte big-endian uint32: maxFrameSize
// is 8 MiB, far below the uint32 limit (~4 GiB), so four bytes are enough. The
// size check below also makes the uint32 conversion safe. The prefix and the
// body are written separately; writeAll handles short writes.
func writeFrame(stream network.Stream, msg proto.Message) error {
	_ = stream.SetWriteDeadline(time.Now().Add(frameTimeout))

	data, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal frame: %w", err)
	}
	if len(data) > maxFrameSize {
		return fmt.Errorf("%w: %d bytes", errFrameTooLarge, len(data))
	}

	// Big-endian length prefix; the check above keeps the conversion safe.
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(data))) //nolint:gosec // bounded above
	if err := writeAll(stream, lenBuf[:]); err != nil {
		return err
	}
	return writeAll(stream, data)
}

// writeAll writes p completely, retrying short writes. A zero-length write
// without an error is treated as errShortWrite to avoid an infinite loop.
func writeAll(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if err != nil {
			return err
		}
		if n == 0 {
			return errShortWrite
		}
		p = p[n:]
	}
	return nil
}
