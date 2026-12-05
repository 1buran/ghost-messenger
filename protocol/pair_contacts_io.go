package protocol

import (
	"errors"
	"io"
)

const maxPairContactsSize = 8 << 20

// ReadPairContacts reads one length-prefixed post-pairing contacts frame.
func ReadPairContacts(r io.Reader) (*GhostPairContacts, error) {
	frame := new(GhostPairContacts)
	if err := ReadProto(r, frame, maxPairContactsSize); err != nil {
		return nil, err
	}
	return frame, nil
}

// WritePairContacts writes one length-prefixed post-pairing contacts frame.
func WritePairContacts(w io.Writer, frame *GhostPairContacts) (int, error) {
	if frame == nil {
		return 0, errors.New("pair contacts frame is nil")
	}
	return WriteProto(w, frame, maxPairContactsSize)
}
