// Package logging provides the application logger: a fan-out slog.Handler
// that writes a plain text line to the console and, when a sink is installed,
// forwards a short line to the UI over SSE.
//
// The console line carries the timestamp, the level and the component:
//
//	2026/09/22 17:44:43 INF [init] ✓ peer connected
//
// The UI frame carries the prefixes, the message and "key: value" attributes,
// because the UI has two levels (Tech and Error) and renders them itself:
//
//	✓ peer connected
//
// Console attributes use "key=value" (grep-friendly), UI attributes use
// "key: value" (readable in a browser).
//
// Prefixes come from WithPrefix, Prefix, Success and Fail and compose into one
// column. The component is console-only.
//
// The package is the single place that knows the concrete handlers, so the
// backend can be replaced later (for example with a zap handler wrapped by
// zapslog) without touching the packages that only call [New].
package logging

import (
	"io"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
)

// level is the shared minimum level of every handler.
var level slog.LevelVar

// console is where the text handler writes; a variable for tests. Diagnostics go
// to stderr, so stdout stays clean for data.
//
// note: on Android stderr lands in logcat as an ERROR record. If that priority
// ever matters, the console can be routed through log.Writer(), which the
// gomobile mobileinit hook points at logcat with the INFO priority.
var (
	consoleMu sync.Mutex
	console   io.Writer = os.Stderr
)

// sink receives records for the UI. The composition root installs it once the
// SSE bus exists; before that the SSE handler drops records.
var sink atomic.Pointer[func(slog.Level, string)]

// SetSink installs the UI sink. It may be called before or after [New].
// A nil sink disables the UI output.
func SetSink(fn func(level slog.Level, text string)) {
	if fn == nil {
		sink.Store(nil)
		return
	}
	sink.Store(&fn)
}

// SetLevel sets the minimum level for both the console and the UI.
func SetLevel(l slog.Level) { level.Set(l) }

// ParseLevel converts a level name ("debug", "info", ...) to a level.
// An empty or invalid value means Info.
func ParseLevel(s string) slog.Level {
	var l slog.Level
	_ = l.UnmarshalText([]byte(s))
	return l
}

// emitConsole writes the line to the console, serialized so that lines never
// interleave.
func emitConsole(_ slog.Level, line []byte) {
	consoleMu.Lock()
	defer consoleMu.Unlock()
	_, _ = console.Write(append(line, '\n'))
}

// emitSSE forwards the line to the UI sink, if one is installed.
func emitSSE(l slog.Level, line []byte) {
	if fn := sink.Load(); fn != nil {
		(*fn)(l, string(line))
	}
}
