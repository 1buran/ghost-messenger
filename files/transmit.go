package files

import (
	"errors"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/transfer"
)

// TransmitComplete carries one acknowledged percentage of an outgoing file
// transfer.
type TransmitComplete struct {
	ID      string
	Percent int
}

// NewProgress returns the transfer.Progress port. It computes the acknowledged
// percentage and dispatches TransmitComplete for Model to publish.
func NewProgress(dispatcher *core.Dispatcher) (transfer.Progress, error) {
	if dispatcher == nil {
		return nil, errors.New("dispatcher is nil")
	}
	return progressFunc(func(id string, done, total int64) {
		percent := 100
		if total > 0 {
			percent = int(float64(done) / float64(total) * 100)
		}
		if percent < 0 {
			percent = 0
		}
		if percent > 100 {
			percent = 100
		}
		dispatcher.Dispatch(TransmitComplete{ID: id, Percent: percent})
	}), nil
}

// progressFunc adapts a closure to transfer.Progress.
type progressFunc func(id string, done, total int64)

// Progress implements transfer.Progress.
func (f progressFunc) Progress(id string, done, total int64) { f(id, done, total) }
