package protocol

import (
	"errors"
	"io"
)

const maxDeviceControlSize = 64 << 10

// ReadDeviceControl reads one length-prefixed device control frame.
func ReadDeviceControl(r io.Reader) (*GhostDeviceControl, error) {
	ctl := new(GhostDeviceControl)
	if err := ReadProto(r, ctl, maxDeviceControlSize); err != nil {
		return nil, err
	}
	return ctl, nil
}

// WriteDeviceControl writes one length-prefixed device control frame.
func WriteDeviceControl(w io.Writer, ctl *GhostDeviceControl) (int, error) {
	if ctl == nil {
		return 0, errors.New("device control is nil")
	}
	return WriteProto(w, ctl, maxDeviceControlSize)
}
