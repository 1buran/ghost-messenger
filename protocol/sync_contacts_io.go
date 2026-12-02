package protocol

import (
	"errors"
	"io"
)

const maxSyncContactsSize = 8 << 20

// ReadSyncContacts reads one length-prefixed sync contacts frame.
func ReadSyncContacts(r io.Reader) (*GhostSyncContacts, error) {
	frame := new(GhostSyncContacts)
	if err := ReadProto(r, frame, maxSyncContactsSize); err != nil {
		return nil, err
	}
	return frame, nil
}

// WriteSyncContacts writes one length-prefixed sync contacts frame.
func WriteSyncContacts(w io.Writer, frame *GhostSyncContacts) (int, error) {
	if frame == nil {
		return 0, errors.New("sync contacts frame is nil")
	}
	return WriteProto(w, frame, maxSyncContactsSize)
}
