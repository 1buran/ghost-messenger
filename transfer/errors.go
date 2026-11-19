package transfer

import (
	"errors"
	"fmt"
)

var errNoFileTransfer = errors.New("file transfer not found")

// errDone is a successful terminal state of a stream scenario.
var errDone = errors.New("file transfer done")

// ResumeError reports that the receiver asked to continue from Offset.
type ResumeError struct {
	Offset int64
}

// Error implements error.
func (e *ResumeError) Error() string {
	return fmt.Sprintf("receiver asked to resume from offset %d", e.Offset)
}

// RemoteError reports an ERROR control sent by the receiver.
type RemoteError struct {
	Offset int64
}

// Error implements error.
func (e *RemoteError) Error() string {
	return fmt.Sprintf("receiver reported a transfer error at offset %d", e.Offset)
}
