package protocol

import (
	"errors"
	"io"
)

const maxPairingSize = 64 << 10

// ReadPairing reads one length-prefixed pairing frame.
func ReadPairing(r io.Reader) (*GhostPairing, error) {
	frame := new(GhostPairing)
	if err := ReadProto(r, frame, maxPairingSize); err != nil {
		return nil, err
	}
	return frame, nil
}

// WritePairing writes one length-prefixed pairing frame.
func WritePairing(w io.Writer, frame *GhostPairing) (int, error) {
	if frame == nil {
		return 0, errors.New("pairing frame is nil")
	}
	return WriteProto(w, frame, maxPairingSize)
}
