package transfer

// Progress receives transfer progress from the sender or the receiver. It is
// called from the stream goroutine and must return quickly.
type Progress interface {
	Progress(id string, done, total int64)
}
