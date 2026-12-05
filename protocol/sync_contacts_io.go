package protocol

import (
	"errors"
	"io"
)

const maxSyncContactsSize = 8 << 20

// ReadSyncContacts reads one length-prefixed contact sync frame.
func ReadSyncContacts(r io.Reader) (*GhostContactSync, error) {
	frame := new(GhostContactSync)
	if err := ReadProto(r, frame, maxSyncContactsSize); err != nil {
		return nil, err
	}
	return frame, nil
}

// WriteSyncContacts writes one length-prefixed contact sync frame.
func WriteSyncContacts(w io.Writer, frame *GhostContactSync) (int, error) {
	if frame == nil {
		return 0, errors.New("sync contacts frame is nil")
	}
	return WriteProto(w, frame, maxSyncContactsSize)
}
