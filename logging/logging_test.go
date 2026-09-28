package logging

import (
	"bytes"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// captureConsole replaces the console writer for the test and restores the
// shared level and sink afterwards. Tests using it must not run in parallel.
func captureConsole(t *testing.T) func() string {
	t.Helper()
	var buf bytes.Buffer
	old := console
	console = &buf
	SetLevel(slog.LevelInfo)
	t.Cleanup(func() {
		console = old
		SetSink(nil)
		SetLevel(slog.LevelInfo)
	})
	return buf.String
}

func TestConsoleFormat(t *testing.T) {
	out := captureConsole(t)
	New("init").Success("node started")

	got := out()
	want := regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} INF \[init\] ✓ node started\n$`)
	if !want.MatchString(got) {
		t.Fatalf("console line = %q, want %q", got, want)
	}
}

func TestPrefixComposition(t *testing.T) {
	out := captureConsole(t)
	logger := New("init").WithPrefix("a").WithPrefix("b")
	logger.Info("msg")
	logger.Info("msg", Prefix("c"))

	lines := strings.Split(strings.TrimSuffix(out(), "\n"), "\n")
	for i, want := range []string{"INF [init] a b msg", "INF [init] a b c msg"} {
		if !strings.HasSuffix(lines[i], want) {
			t.Fatalf("line %d = %q, want suffix %q", i, lines[i], want)
		}
	}
}

func TestPrefixEdgeCases(t *testing.T) {
	out := captureConsole(t)
	logger := New("init")

	logger.WithPrefix("").Info("no prefix arg", Prefix(""))
	logger.Info("plain attr", "prefix", "x")

	got := out()
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	for i, want := range []string{"INF [init] no prefix arg", "INF [init] plain attr prefix=x"} {
		if !strings.HasSuffix(lines[i], want) {
			t.Fatalf("line %d = %q, want suffix %q", i, lines[i], want)
		}
	}
}

func TestSuccessFailKeepHelpersAfterWith(t *testing.T) {
	out := captureConsole(t)
	logger := New("bot").With("peer", "abc")

	logger.Success("connected")
	logger.Fail("read failed", "error", errors.New("EOF"))

	got := out()
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	for i, want := range []string{
		"INF [bot] ✓ connected peer=abc",
		"ERR [bot] ✕ read failed peer=abc error=EOF",
	} {
		if !strings.HasSuffix(lines[i], want) {
			t.Fatalf("line %d = %q, want suffix %q", i, lines[i], want)
		}
	}
}

func TestSSESink(t *testing.T) {
	captureConsole(t)

	type frame struct {
		level slog.Level
		text  string
	}
	var (
		mu     sync.Mutex
		frames []frame
	)
	SetSink(func(l slog.Level, text string) {
		mu.Lock()
		defer mu.Unlock()
		frames = append(frames, frame{l, text})
	})

	logger := New("bot")
	logger.Success("node started")
	logger.Fail("failed to read message", "error", errors.New("unexpected EOF"))
	logger.With("peer", "abc").Info("connected", "id", "12D3")

	mu.Lock()
	defer mu.Unlock()
	if len(frames) != 3 {
		t.Fatalf("frames = %d, want 3", len(frames))
	}
	if want := (frame{slog.LevelInfo, "✓ node started"}); frames[0] != want {
		t.Fatalf("frames[0] = %+v, want %+v", frames[0], want)
	}
	if want := `✕ failed to read message error: unexpected EOF`; frames[1].text != want {
		t.Fatalf("frames[1].text = %q, want %q", frames[1].text, want)
	}
	if want := "connected peer: abc id: 12D3"; frames[2].text != want {
		t.Fatalf("frames[2].text = %q, want %q", frames[2].text, want)
	}
}

func TestLevelFiltersBothSinks(t *testing.T) {
	out := captureConsole(t)

	var (
		mu    sync.Mutex
		texts []string
	)
	SetSink(func(_ slog.Level, text string) {
		mu.Lock()
		defer mu.Unlock()
		texts = append(texts, text)
	})

	SetLevel(slog.LevelWarn)
	logger := New("core")
	logger.Info("hidden")
	logger.Warn("shown")

	if strings.Contains(out(), "hidden") {
		t.Fatalf("console has a filtered line: %q", out())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(texts) != 1 || texts[0] != "shown" {
		t.Fatalf("sse texts = %q, want [\"shown\"]", texts)
	}
}

func TestAttrsAndGroups(t *testing.T) {
	out := captureConsole(t)
	New("news").With("user", "abc").WithGroup("peer").Info("connected", "id", "12D3")

	if got, want := out(), "user=abc peer.id=12D3\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("console line = %q, want suffix %q", got, want)
	}
}

func TestConcurrent(t *testing.T) {
	out := captureConsole(t)

	var (
		mu     sync.Mutex
		frames int
	)
	SetSink(func(slog.Level, string) {
		mu.Lock()
		defer mu.Unlock()
		frames++
	})

	const n = 50
	logger := New("init")
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			logger.Info("line", "n", i)
		})
	}
	wg.Wait()

	lines := strings.Split(strings.TrimSuffix(out(), "\n"), "\n")
	if len(lines) != n {
		t.Fatalf("console lines = %d, want %d", len(lines), n)
	}
	line := regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} INF \[init\] line n=\d+$`)
	for _, l := range lines {
		if !line.MatchString(l) {
			t.Fatalf("malformed console line: %q", l)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if frames != n {
		t.Fatalf("sse frames = %d, want %d", frames, n)
	}
}
