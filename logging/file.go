package logging

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// logFile owns an optional append-only log file. The mutex serializes writes
// so lines from concurrent loggers do not interleave.
type logFile struct {
	mu   sync.Mutex
	file *os.File
}

// Set opens path for append and swaps it in. An empty path closes the file.
func (l *logFile) Set(path string) error {
	if path == "" {
		l.mu.Lock()
		old := l.file
		l.file = nil
		l.mu.Unlock()
		if old != nil {
			_ = old.Close()
		}
		return nil
	}

	// The caller chooses the log location; it is not an HTTP-controlled value.
	next, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // path is supplied by the local composition root
	if err != nil {
		return fmt.Errorf("failed to open log file: %w", err)
	}

	l.mu.Lock()
	old := l.file
	l.file = next
	l.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	return nil
}

// WriteLine appends one already formatted slog line.
func (l *logFile) WriteLine(line []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	_, _ = l.file.Write(append(line, '\n'))
}

// WritePayload appends a timestamped diagnostic payload.
func (l *logFile) WritePayload(component string, payload []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	_, _ = fmt.Fprintf(l.file, "%s DBG [%s] %s\n", time.Now().Format(timeLayout), component, payload)
}
