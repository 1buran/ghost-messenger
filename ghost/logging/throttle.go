package logging

import (
	"sync"
	"time"
)

// throttleWindow is how long a bucket collects a repeated message. It is both
// the period after which the bucket is reported and the pause that ends a burst.
// The node checks offline peers once a minute, so such a message is printed once
// and then reported as one summary line every five minutes.
const throttleWindow = 5 * time.Minute

// maxSuppressed reports a bucket early once it holds that many lines, so a short
// intense burst is not lost when it stops before the window ends.
const maxSuppressed = 100

// summaryMark leads a summary line, ≡ standing for the identical lines it
// replaces:
//
//	2026/09/24 14:14:07 INF [node] ≡ 4 more: ◯ Azazel status=offline
const summaryMark = "≡"

// maxBuckets bounds the tracker: every bucket owns a watcher goroutine, so the
// cap bounds both the map and the goroutines. One client is unlikely to have more
// than 128 messages repeating at the same time; beyond that a new message is
// printed without being tracked until a bucket expires.
const maxBuckets = 128

// tracker counts repeated log lines.
//
// A message is identified by the hash of its words (see hashLogMessage), so the
// order of the attributes does not matter and different aliases fall into
// different buckets.
type tracker struct {
	mu      sync.Mutex
	window  time.Duration
	buckets map[uint64]*bucket
}

// bucket collects the current burst of a message. It is never replaced: Throttle
// resets it when the burst is reported or interrupted, and a background watcher
// deletes it once the message has been silent for a whole window.
type bucket struct {
	first      time.Time // when the burst started
	last       time.Time // when the message was last seen
	suppressed int       // identical lines suppressed since the burst started
}

// reset starts a new burst at ts.
func (b *bucket) reset(ts time.Time) {
	b.first, b.last, b.suppressed = ts, ts, 0
}

// newTracker returns an empty tracker with the default window.
func newTracker() *tracker {
	return &tracker{window: throttleWindow, buckets: make(map[uint64]*bucket)}
}

// Throttle registers the message seen at msgTs. It reports whether the message
// must be suppressed and, when it must not, how many identical lines were
// suppressed since the last printed one, so the caller can report them as a
// summary.
//
// The first message of a burst is printed; the following ones fill the bucket.
// The bucket is reported and reset once the window elapsed or maxSuppressed lines
// accumulated. A pause longer than the window ends the burst first: its count is
// discarded, so a message that reappears after a long silence starts over instead
// of leaking its old count.
func (t *tracker) Throttle(msg string, msgTs time.Time) (suppressed int, throttled bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	msgHash := hashLogMessage(msg)

	b, ok := t.buckets[msgHash]
	if !ok {
		t.addBucket(msgHash, msgTs)
		return 0, false
	}

	// A pause longer than the window ends the burst and discards its count.
	if msgTs.Sub(b.last) >= t.window {
		b.reset(msgTs)
		return 0, false
	}

	b.last = msgTs
	if msgTs.Sub(b.first) < t.window && b.suppressed < maxSuppressed {
		b.suppressed++
		return 0, true
	}

	suppressed = b.suppressed
	b.reset(msgTs)
	return suppressed, false
}

// addBucket stores a new bucket for msgHash and starts a watcher that deletes it
// once the message has not been seen for a whole window. A full map is left as
// it is: the message is then printed instead of tracked, so memory stays bounded.
func (t *tracker) addBucket(msgHash uint64, ts time.Time) {
	if len(t.buckets) >= maxBuckets {
		return
	}
	b := &bucket{first: ts, last: ts}
	t.buckets[msgHash] = b
	go t.watch(msgHash)
}

// watch deletes the bucket once the message has not been seen for a whole window.
// Throttle never replaces a bucket, it resets it in place, so the bucket under
// the key stays the same and watching the key is enough: no pointer to compare.
func (t *tracker) watch(msgHash uint64) {
	ticker := time.NewTicker(t.window)
	defer ticker.Stop()

	for !t.delExpired(msgHash) {
		<-ticker.C
	}
}

// delExpired deletes the bucket once the message has not been seen for a whole
// window and reports whether the watcher can stop. It stops as well when the
// bucket is already gone.
func (t *tracker) delExpired(msgHash uint64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	b, ok := t.buckets[msgHash]
	if !ok {
		return true
	}
	if time.Since(b.last) < t.window {
		return false
	}
	delete(t.buckets, msgHash)
	return true
}
