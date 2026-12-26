package protocol

import (
	"errors"
	"io"
)

const maxSyncCertsSize = 8 << 20

// ReadSyncCerts reads one length-prefixed certificate sync frame.
func ReadSyncCerts(r io.Reader) (*GhostCertsSync, error) {
	frame := new(GhostCertsSync)
	if err := ReadProto(r, frame, maxSyncCertsSize); err != nil {
		return nil, err
	}
	return frame, nil
}

// WriteSyncCerts writes one length-prefixed certificate sync frame.
func WriteSyncCerts(w io.Writer, frame *GhostCertsSync) (int, error) {
	if frame == nil {
		return 0, errors.New("sync certs frame is nil")
	}
	return WriteProto(w, frame, maxSyncCertsSize)
}
