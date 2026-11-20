package transfer

import (
	"fmt"
	"io"
)

// Source is a random-access byte source for an outgoing transfer. *os.File
// satisfies it. ReadAt is called with the next offset; a sequential source may
// reject any other offset.
type Source interface {
	io.ReaderAt
	io.Closer
}

// StreamSource adapts a sequential stream, such as an HTTP request body, to
// Source. The stream must start at off; ReadAt accepts only the next offset.
type StreamSource struct {
	r   io.Reader
	off int64
}

// NewStreamSource returns a Source over r that starts at off.
func NewStreamSource(r io.Reader, off int64) *StreamSource {
	return &StreamSource{r: r, off: off}
}

// ReadAt implements Source. The underlying reader is a stream of the whole
// file remainder from the starting offset to the end; a successful transfer
// consumes all of it, but each call takes only len(p) bytes (or
// returns an error) and advances the stream. The chunk size is not known
// here: the caller chooses len(p), and readChunk sizes it from
// Transfer.ChunkSize. For the web path this stream is the body of one
// long-lived PUT, which the browser fills from the on-disk File as the body is
// read.
func (s *StreamSource) ReadAt(p []byte, off int64) (int, error) {
	if off != s.off {
		return 0, fmt.Errorf("stream source is at %d, want %d", s.off, off)
	}
	n, err := io.ReadFull(s.r, p)
	s.off += int64(n)
	return n, err
}

// Close implements Source. The HTTP server owns the request body.
func (s *StreamSource) Close() error { return nil }
