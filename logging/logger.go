package logging

import (
	"log/slog"
)

// prefixKey is the attribute key of a prefix. The value carries a private type,
// so an ordinary attribute with the same key is rendered as usual.
const prefixKey = "prefix"

// prefix is the value type of a prefix attribute.
type prefix string

// Prefix returns an attribute rendered before the message. Prefixes are joined
// with a space, so calls compose:
//
//	logger.WithPrefix("✓").Info("peer connected")
//	// 2026/09/22 17:44:43 INF [init] ✓ peer connected
func Prefix(s string) slog.Attr { return slog.Any(prefixKey, prefix(s)) }

var (
	// Success is the ✓ prefix.
	Success = Prefix("✓")
	// Fail is the ✕ prefix.
	Fail = Prefix("✕")
)

// Logger is a [slog.Logger] with prefix helpers. [New] returns it so that call
// sites can write logger.Success(...) and logger.WithPrefix(...).
type Logger struct {
	*slog.Logger
}

// New returns a logger for the given component. The component is printed on
// the console only, in brackets: New("init") renders the "[init]" column.
//
// Each output throttles repeated lines on its own, so a burst of identical
// diagnostics is collapsed into one summary line per window.
func New(component string) *Logger {
	handlers := []slog.Handler{
		&handler{component: component, console: true, kvSep: "=",
			emit: emitConsole, throttle: newTracker()},
		&handler{component: component, kvSep: ": ",
			emit: emitSSE, throttle: newTracker()},
	}
	if debug {
		handlers = append(handlers, &handler{
			component: component, console: true, kvSep: "=", emit: emitFile,
		})
	}
	return &Logger{slog.New(slog.NewMultiHandler(handlers...))}
}

// WithPrefix appends a prefix and returns a new logger. Successive calls
// compose: WithPrefix("a").WithPrefix("b") renders "a b".
func (l *Logger) WithPrefix(s string) *Logger {
	if s == "" {
		return l
	}
	return &Logger{l.Logger.With(Prefix(s))}
}

// Success logs the message at Info level with the ✓ prefix.
func (l *Logger) Success(msg string, args ...any) {
	l.Info(msg, append(args, Success)...)
}

// Fail logs the message at Error level with the ✕ prefix.
func (l *Logger) Fail(msg string, args ...any) {
	l.Error(msg, append(args, Fail)...)
}

// With returns a logger with the given attributes. The prefix helpers stay
// available on the result.
func (l *Logger) With(args ...any) *Logger {
	return &Logger{l.Logger.With(args...)}
}

// WithGroup returns a logger with the given group opened. The prefix helpers
// stay available on the result.
func (l *Logger) WithGroup(name string) *Logger {
	return &Logger{l.Logger.WithGroup(name)}
}
