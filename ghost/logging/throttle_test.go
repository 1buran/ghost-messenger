package logging

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// newTestTracker returns a tracker with the given window and no buckets.
func newTestTracker(window time.Duration) *tracker {
	return &tracker{window: window, buckets: make(map[uint64]*bucket)}
}

// drain lets the watchers of tr exit before the synctest bubble closes: it empties
// the tracker and moves the fake clock past one window, so every watcher wakes up,
// finds no bucket and stops. Without it the bubble would deadlock on the watchers
// still blocked on their tickers.
func drain(tr *tracker) {
	tr.mu.Lock()
	clear(tr.buckets)
	tr.mu.Unlock()
	time.Sleep(tr.window)
	synctest.Wait()
}

// testHandler returns a console handler with its own throttle window and the
// captured console output.
func testHandler(t *testing.T, window time.Duration) (*handler, func() string) {
	t.Helper()
	out := captureConsole(t)
	return &handler{
		component: "node",
		console:   true,
		kvSep:     "=",
		emit:      emitConsole,
		throttle:  newTestTracker(window),
	}, out
}

// record builds a record the way slog does, with an explicit time.
func record(at time.Time, level slog.Level, msg string, attrs ...slog.Attr) slog.Record {
	r := slog.NewRecord(at, level, msg, 0)
	r.AddAttrs(attrs...)
	return r
}

func offline() slog.Attr { return slog.String("status", "offline") }

// bodies returns the console lines without their timestamp column.
func bodies(out string) []string {
	out = strings.TrimSuffix(out, "\n")
	if out == "" {
		return nil
	}
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if parts := strings.SplitN(l, " ", 3); len(parts) == 3 {
			lines[i] = parts[2]
		}
	}
	return lines
}

func assertBodies(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("lines = %d, want %d:\n got: %q\nwant: %q", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTrackerWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		testStart := time.Now()
		tr := newTestTracker(5 * time.Minute)
		cases := []struct {
			at         time.Time
			suppressed int
			throttled  bool
		}{
			{testStart, 0, false},                       // the first line is printed
			{testStart.Add(time.Minute), 0, true},       // suppressed
			{testStart.Add(2 * time.Minute), 0, true},   // suppressed
			{testStart.Add(5 * time.Minute), 2, false},  // the window elapsed: 2 were suppressed
			{testStart.Add(6 * time.Minute), 0, true},   // the bucket was reset: the burst continues
			{testStart.Add(7 * time.Minute), 0, true},   // suppressed
			{testStart.Add(11 * time.Minute), 2, false}, // the next window: 2 were suppressed
		}
		for i, c := range cases {
			suppressed, throttled := tr.Throttle("◯ Azazel status=offline", c.at)
			if suppressed != c.suppressed || throttled != c.throttled {
				t.Fatalf("case %d: got (%d, %t), want (%d, %t)", i, suppressed, throttled, c.suppressed, c.throttled)
			}
		}
		drain(tr)
	})
}

func TestTrackerDiscardsStaleCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		testStart := time.Now()
		tr := newTestTracker(5 * time.Minute)

		// A short burst at the start...
		for _, at := range []time.Time{testStart, testStart.Add(time.Minute), testStart.Add(2 * time.Minute), testStart.Add(3 * time.Minute)} {
			tr.Throttle("line", at)
		}
		// ...then silence, and the same line 39 minutes later: the new burst must
		// start over instead of reporting the count of a long gone one.
		if suppressed, throttled := tr.Throttle("line", testStart.Add(42*time.Minute)); suppressed != 0 || throttled {
			t.Fatalf("got (%d, %t), want (0, false): the stale count must not leak", suppressed, throttled)
		}
		for i := range 4 {
			if _, throttled := tr.Throttle("line", testStart.Add(43*time.Minute+time.Duration(i)*time.Minute)); !throttled {
				t.Fatalf("occurrence %d must be suppressed", i)
			}
		}
		if suppressed, throttled := tr.Throttle("line", testStart.Add(47*time.Minute)); suppressed != 4 || throttled {
			t.Fatalf("got (%d, %t), want (4, false)", suppressed, throttled)
		}
		drain(tr)
	})
}

func TestTrackerStaysBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		testStart := time.Now()
		tr := newTestTracker(5 * time.Minute)
		for i := range 2 * maxBuckets {
			at := testStart.Add(time.Duration(i) * time.Millisecond)
			if _, throttled := tr.Throttle(fmt.Sprintf("line-%d", i), at); throttled {
				t.Fatalf("line %d was throttled although it was seen once", i)
			}
			if n := len(tr.buckets); n > maxBuckets {
				t.Fatalf("buckets = %d after %d lines, want <= %d", n, i+1, maxBuckets)
			}
		}

		if _, ok := tr.buckets[hashLogMessage("line-0")]; !ok {
			t.Fatal("a bucket within the limit must be stored")
		}
		last := hashLogMessage(fmt.Sprintf("line-%d", 2*maxBuckets-1))
		if _, ok := tr.buckets[last]; ok {
			t.Fatal("a bucket beyond the limit must not be stored")
		}
		drain(tr)
	})
}

func TestTrackerIgnoresWordOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		testStart := time.Now()
		tr := newTestTracker(5 * time.Minute)

		// The same peer addresses in a different order are the same message.
		first := `✕ Connect to Azazel="[/ip4/12.1.1.1/tcp/41231 /ip4/192.168.3.21/tcp/41231]"`
		second := `✕ Connect to Azazel="[/ip4/192.168.3.21/tcp/41231 /ip4/12.1.1.1/tcp/41231]"`

		if _, throttled := tr.Throttle(first, testStart); throttled {
			t.Fatal("the first message must be printed")
		}
		if _, throttled := tr.Throttle(second, testStart.Add(time.Second)); !throttled {
			t.Fatal("the message with the reordered addresses must be throttled")
		}
		drain(tr)
	})
}

// TestTrackerBurstStopsAndResumes walks a realistic timeline: three messages a
// minute apart, a long silence, then two more of the same. The first message of
// each burst is printed and the rest are suppressed; the two suppressed before
// the silence are never reported, because the burst stopped before its window
// elapsed and the watcher only deletes the bucket. That is intended: the tracker
// collapses a stream of duplicates, it does not account for every suppressed line.
func TestTrackerBurstStopsAndResumes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := newTestTracker(5 * time.Minute)
		steps := []struct {
			wait       time.Duration
			suppressed int
			throttled  bool
		}{
			{0, 0, false},                // the burst starts: printed
			{time.Minute, 0, true},       // suppressed
			{time.Minute, 0, true},       // suppressed
			{37 * time.Minute, 0, false}, // the old burst is long gone: printed again
			{time.Minute, 0, true},       // the new burst goes on
		}
		for i, s := range steps {
			time.Sleep(s.wait)
			suppressed, throttled := tr.Throttle("◯ Azazel status=offline", time.Now())
			if suppressed != s.suppressed || throttled != s.throttled {
				t.Fatalf("step %d: got (%d, %t), want (%d, %t)", i, suppressed, throttled, s.suppressed, s.throttled)
			}
		}
		drain(tr)
	})
}

// TestTrackerReportsWhileBurstGoesOn walks a burst that crosses the window: the
// first message is printed, the next four are suppressed, and the message that
// crosses the window reports them as a summary while the burst goes on.
func TestTrackerReportsWhileBurstGoesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := newTestTracker(5 * time.Minute)
		steps := []struct {
			wait       time.Duration
			suppressed int
			throttled  bool
		}{
			{0, 0, false},           // the burst starts: printed
			{time.Minute, 0, true},  // suppressed
			{time.Minute, 0, true},  // suppressed
			{time.Minute, 0, true},  // suppressed
			{time.Minute, 0, true},  // suppressed
			{time.Minute, 4, false}, // the window elapsed: 4 were suppressed
			{time.Minute, 0, true},  // the burst goes on
		}
		for i, s := range steps {
			time.Sleep(s.wait)
			suppressed, throttled := tr.Throttle("◯ Azazel status=offline", time.Now())
			if suppressed != s.suppressed || throttled != s.throttled {
				t.Fatalf("step %d: got (%d, %t), want (%d, %t)", i, suppressed, throttled, s.suppressed, s.throttled)
			}
		}
		drain(tr)
	})
}

func TestWatcherDeletesIdleBucket(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := newTestTracker(time.Minute)
		hash := hashLogMessage("msg")
		now := time.Now()
		tr.buckets[hash] = &bucket{first: now, last: now}
		go tr.watch(hash)

		// The bubble has a fake clock: this sleep moves it a whole window forward
		// in no time, so the watcher sees the bucket idle and deletes it.
		time.Sleep(time.Minute)
		synctest.Wait()

		tr.mu.Lock()
		_, ok := tr.buckets[hash]
		tr.mu.Unlock()
		if ok {
			t.Fatal("the watcher must delete an idle bucket")
		}
	})
}

func TestHandlerThrottlesRepeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		testStart := time.Now()
		h, out := testHandler(t, 5*time.Minute)
		off := h.WithAttrs([]slog.Attr{Prefix("◯")}).(*handler)

		for i := range 11 {
			r := record(testStart.Add(time.Duration(i)*time.Minute), slog.LevelInfo, "Azazel", offline())
			if err := off.Handle(context.Background(), r); err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
		}

		assertBodies(t, bodies(out()), []string{
			"INF [node] ◯ Azazel status=offline",
			"INF [node] ◯ Azazel status=offline ... 4 suppressed ...",
			"INF [node] ◯ Azazel status=offline ... 4 suppressed ...", // the next window
		})
		drain(h.throttle)
	})
}

func TestHandlerKeepsAliasesApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		testStart := time.Now()
		h, out := testHandler(t, 5*time.Minute)
		handle := func(at time.Time, alias string) {
			if err := h.Handle(context.Background(), record(at, slog.LevelInfo, alias, offline())); err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
		}

		handle(testStart, "Azazel")
		handle(testStart.Add(time.Minute), "Alice")
		handle(testStart.Add(2*time.Minute), "Azazel")
		handle(testStart.Add(3*time.Minute), "Azazel")
		handle(testStart.Add(4*time.Minute), "Azazel")
		handle(testStart.Add(5*time.Minute), "Azazel")

		assertBodies(t, bodies(out()), []string{
			"INF [node] Azazel status=offline",
			"INF [node] Alice status=offline",
			"INF [node] Azazel status=offline ... 3 suppressed ...",
		})
		drain(h.throttle)
	})
}

func TestHandlerThrottlesAllLevels(t *testing.T) {
	for _, l := range []slog.Level{slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		t.Run(l.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				testStart := time.Now()
				h, out := testHandler(t, 5*time.Minute)
				handle := func(at time.Time) {
					if err := h.Handle(context.Background(), record(at, l, "boom")); err != nil {
						t.Fatalf("Handle() error = %v", err)
					}
				}

				handle(testStart)
				handle(testStart.Add(time.Second))
				handle(testStart.Add(2 * time.Second))
				handle(testStart.Add(5 * time.Minute))

				assertBodies(t, bodies(out()), []string{
					levelShort(l) + " [node] boom",
					levelShort(l) + " [node] boom ... 2 suppressed ...",
				})
				drain(h.throttle)
			})
		})
	}
}

func TestHandlerThrottlesUI(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		testStart := time.Now()
		out := captureConsole(t)

		var frames []string
		SetSink(func(_ slog.Level, text string) { frames = append(frames, text) })

		h := &handler{
			component: "node",
			kvSep:     ": ",
			emit:      emitSSE,
			throttle:  newTestTracker(time.Minute),
		}
		off := h.WithAttrs([]slog.Attr{Prefix("◯")}).(*handler)

		for _, at := range []time.Time{testStart, testStart.Add(10 * time.Second), testStart.Add(30 * time.Second), testStart.Add(time.Minute)} {
			if err := off.Handle(context.Background(), record(at, slog.LevelInfo, "Azazel", offline())); err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
		}

		want := []string{
			"◯ Azazel status: offline",
			"◯ Azazel status: offline ... 2 suppressed ...",
		}
		if len(frames) != len(want) {
			t.Fatalf("frames = %q, want %q", frames, want)
		}
		for i := range want {
			if frames[i] != want[i] {
				t.Fatalf("frames[%d] = %q, want %q", i, frames[i], want[i])
			}
		}
		if out() != "" {
			t.Fatalf("console = %q, want empty", out())
		}
		drain(h.throttle)
	})
}
