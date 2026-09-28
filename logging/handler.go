package logging

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// timeLayout is the timestamp layout of console lines.
const timeLayout = "2006/01/02 15:04:05"

// handler renders a record as a single plain line. The console line carries
// the timestamp, the level, the component and "key=value" attributes; the UI
// frame carries only the prefixes, the message and "key: value" attributes,
// because the UI has two levels (Tech and Error) and renders them itself.
//
// Attribute values are quoted on the console only: a UI client draws a frame as
// it is, so a quoted value would show the quotes around it.
//
//	2026/09/22 14:29:18 INF [init] ✕ read failed error="EOF"   (console)
//	✕ read failed error: EOF                                   (UI)
//
// The line is split into a head (the console timestamp, level and component)
// and a body (the prefixes, the message and the attributes). The body is hashed
// into the throttle key, so repeated lines collapse without their timestamp.
type handler struct {
	component string
	console   bool
	emit      func(slog.Level, []byte)
	kvSep     string // "=" on the console, ": " in the UI
	prefix    string
	pre       []byte // attributes preformatted by WithAttrs
	groups    []string
	throttle  *tracker // nil disables throttling
}

var _ slog.Handler = (*handler)(nil)

// Enabled reports whether the shared level allows the record.
func (h *handler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= level.Level()
}

// Handle formats the record and passes the line to the emit function. A repeated
// body is suppressed and counted in a trailing suffix, the way the runtime marks
// the frames it elides, so the summary line looks like the original one:
//
//	✕ Connect to Azazel: [/ip4/.../tcp/41231] ... 4 suppressed ...
func (h *handler) Handle(_ context.Context, r slog.Record) error {
	// Record prefixes are rendered before the message, so they are collected
	// first; the second pass renders the remaining attributes.
	p := h.prefix
	r.Attrs(func(a slog.Attr) bool {
		if s, ok := prefixOf(a); ok {
			p = joinPrefix(p, s)
		}
		return true
	})

	head := make([]byte, 0, 64)
	if h.console {
		head = append(head, r.Time.Format(timeLayout)...)
		head = appendSpace(head)
		head = append(head, levelShort(r.Level)...)
		if h.component != "" {
			head = appendSpace(head)
			head = append(head, '[')
			head = append(head, h.component...)
			head = append(head, ']')
		}
	}

	body := make([]byte, 0, 128)
	if p != "" {
		body = append(body, p...)
	}
	body = appendSpace(body)
	body = append(body, r.Message...)
	body = append(body, h.pre...)
	r.Attrs(func(a slog.Attr) bool {
		if _, ok := prefixOf(a); ok {
			return true // already rendered
		}
		body = h.appendAttr(body, h.groups, a)
		return true
	})

	// Every level is throttled, errors included: a network failure can flood
	// the log the same way the node status does.
	if h.throttle != nil {
		suppressed, throttled := h.throttle.Throttle(string(body), r.Time)
		if throttled {
			return nil
		}
		if suppressed > 0 {
			suffix := " ... " + strconv.Itoa(suppressed) + " suppressed ..."
			body = append(body, suffix...)
		}
	}

	h.emit(r.Level, append(appendSpace(head), body...))
	return nil
}

// WithAttrs returns a handler with the attributes pre-applied. Prefixes extend
// the prefix column; the other attributes are formatted right away, so
// attributes added later under a group do not retroactively qualify them.
func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	c := *h
	for _, a := range attrs {
		if s, ok := prefixOf(a); ok {
			c.prefix = joinPrefix(c.prefix, s)
			continue
		}
		c.pre = h.appendAttr(slices.Clip(c.pre), h.groups, a)
	}
	return &c
}

// WithGroup returns a handler that qualifies following attributes with name.
func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.groups = append(slices.Clip(h.groups), name)
	return &c
}

// appendSpace adds a separating space unless the buffer is still empty.
func appendSpace(buf []byte) []byte {
	if len(buf) > 0 {
		buf = append(buf, ' ')
	}
	return buf
}

// prefixOf reports whether the attribute is a prefix and returns its value.
func prefixOf(a slog.Attr) (string, bool) {
	if a.Key != prefixKey {
		return "", false
	}
	v, ok := a.Value.Resolve().Any().(prefix)
	if !ok {
		return "", false
	}
	return string(v), true
}

// joinPrefix appends s to the space-joined prefix, skipping empty parts.
func joinPrefix(cur, s string) string {
	switch {
	case s == "":
		return cur
	case cur == "":
		return s
	default:
		return cur + " " + s
	}
}

// levelShort maps a level to a three-letter abbreviation so levels align.
func levelShort(l slog.Level) string {
	switch l {
	case slog.LevelDebug:
		return "DBG"
	case slog.LevelInfo:
		return "INF"
	case slog.LevelWarn:
		return "WRN"
	case slog.LevelError:
		return "ERR"
	default:
		return l.String()
	}
}

func (h *handler) appendAttrs(buf []byte, groups []string, attrs ...slog.Attr) []byte {
	for _, a := range attrs {
		buf = h.appendAttr(buf, groups, a)
	}
	return buf
}

func (h *handler) appendAttr(buf []byte, groups []string, a slog.Attr) []byte {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return buf
	}
	if a.Value.Kind() == slog.KindGroup {
		g := a.Value.Group()
		if len(g) == 0 {
			return buf
		}
		prefix := groups
		if a.Key != "" {
			prefix = append(slices.Clip(groups), a.Key)
		}
		return h.appendAttrs(buf, prefix, g...)
	}

	key := a.Key
	if len(groups) > 0 {
		key = strings.Join(groups, ".") + "." + key
	}
	buf = append(buf, ' ')
	buf = append(buf, key...)
	buf = append(buf, h.kvSep...)
	return appendValue(buf, a.Value, h.console)
}

func appendValue(buf []byte, v slog.Value, console bool) []byte {
	if v.Kind() == slog.KindTime {
		return append(buf, v.Time().Format(time.RFC3339)...)
	}
	if console {
		return appendQuoted(buf, fmt.Sprint(v.Any()))
	}
	return append(buf, fmt.Sprint(v.Any())...)
}

func appendQuoted(buf []byte, s string) []byte {
	if !needsQuoting(s) {
		return append(buf, s...)
	}
	return append(buf, strconv.Quote(s)...)
}

// needsQuoting reports whether a value must be quoted to stay unambiguous.
func needsQuoting(s string) bool {
	if s == "" {
		return true
	}
	for _, r := range s {
		if r <= ' ' || r == 0x7f || r == '"' || r == '=' || !unicode.IsPrint(r) {
			return true
		}
	}
	return false
}
