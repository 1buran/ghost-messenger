package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"google.golang.org/protobuf/proto"
)

const maxDeviceControlSize = 64 << 10

// ErrDeviceControlTooLarge reports a device control frame above the size limit.
var ErrDeviceControlTooLarge = errors.New("device control frame is too large")

// ReadDeviceControl reads one length-prefixed device control frame.
func ReadDeviceControl(r io.Reader) (*GhostDeviceControl, error) {
	var lengthBuf [4]byte
	if _, err := io.ReadFull(r, lengthBuf[:]); err != nil {
		return nil, err
	}

	length := binary.BigEndian.Uint32(lengthBuf[:])
	if length > maxDeviceControlSize {
		return nil, fmt.Errorf("%w: %d bytes", ErrDeviceControlTooLarge, length)
	}

	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}

	ctl := new(GhostDeviceControl)
	if err := proto.Unmarshal(data, ctl); err != nil {
		return nil, fmt.Errorf("failed to unmarshal device control: %w", err)
	}
	return ctl, nil
}

// WriteDeviceControl writes one length-prefixed device control frame.
func WriteDeviceControl(w io.Writer, ctl *GhostDeviceControl) (int, error) {
	if ctl == nil {
		return 0, errors.New("device control is nil")
	}

	data, err := proto.Marshal(ctl)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal device control: %w", err)
	}
	if len(data) > maxDeviceControlSize {
		return 0, fmt.Errorf("%w: %d bytes", ErrDeviceControlTooLarge, len(data))
	}

	var lengthBuf [4]byte
	binary.BigEndian.PutUint32(lengthBuf[:], uint32(len(data))) //nolint:gosec // length is bounded by the check above

	n, err := w.Write(lengthBuf[:])
	if err != nil {
		return n, err
	}
	nn, err := w.Write(data)
	return n + nn, err
}
