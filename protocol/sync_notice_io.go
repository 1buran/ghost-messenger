package protocol

import "io"

// ReadSyncNotice reads one sync notice frame.
func ReadSyncNotice(r io.Reader) (*SyncNotice, error) {
	notice := new(SyncNotice)
	if err := ReadProto(r, notice, MaxMessageSize); err != nil {
		return nil, err
	}
	return notice, nil
}

// WriteSyncNotice writes one sync notice frame.
func WriteSyncNotice(w io.Writer, notice *SyncNotice) (int, error) {
	return WriteProto(w, notice, MaxMessageSize)
}
