package protocol

import (
	"errors"
	"io"
)

const maxSyncNodesSize = 1 << 20

// ReadSyncNodes reads one length-prefixed node sync frame.
func ReadSyncNodes(r io.Reader) (*GhostNodesSync, error) {
	frame := new(GhostNodesSync)
	if err := ReadProto(r, frame, maxSyncNodesSize); err != nil {
		return nil, err
	}
	return frame, nil
}

// WriteSyncNodes writes one length-prefixed node sync frame.
func WriteSyncNodes(w io.Writer, frame *GhostNodesSync) (int, error) {
	if frame == nil {
		return 0, errors.New("sync nodes frame is nil")
	}
	return WriteProto(w, frame, maxSyncNodesSize)
}
