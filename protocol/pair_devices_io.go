package protocol

import (
	"errors"
	"io"
)

const maxPairDevicesSize = 64 << 10

// ReadPairDevices reads one length-prefixed pairing frame.
func ReadPairDevices(r io.Reader) (*GhostPairDevices, error) {
	frame := new(GhostPairDevices)
	if err := ReadProto(r, frame, maxPairDevicesSize); err != nil {
		return nil, err
	}
	return frame, nil
}

// WritePairDevices writes one length-prefixed pairing frame.
func WritePairDevices(w io.Writer, frame *GhostPairDevices) (int, error) {
	if frame == nil {
		return 0, errors.New("pairing frame is nil")
	}
	return WriteProto(w, frame, maxPairDevicesSize)
}
