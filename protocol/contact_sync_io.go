package protocol

import (
	"errors"
	"io"
)

const maxContactSyncSize = 8 << 20

// ReadContactSync reads one length-prefixed contact sync frame.
func ReadContactSync(r io.Reader) (*GhostContactSync, error) {
	frame := new(GhostContactSync)
	if err := ReadProto(r, frame, maxContactSyncSize); err != nil {
		return nil, err
	}
	return frame, nil
}

// WriteContactSync writes one length-prefixed contact sync frame.
func WriteContactSync(w io.Writer, frame *GhostContactSync) (int, error) {
	if frame == nil {
		return 0, errors.New("contact sync frame is nil")
	}
	return WriteProto(w, frame, maxContactSyncSize)
}
