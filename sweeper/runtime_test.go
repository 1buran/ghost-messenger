package sweeper

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

type fakeRuntime struct {
	keys map[string]string
}

func newFakeRuntime() *fakeRuntime {
	return &fakeRuntime{keys: make(map[string]string)}
}

func (f *fakeRuntime) SaveRuntime(key string, value []byte) error {
	f.keys[key] = string(value)
	return nil
}

func (f *fakeRuntime) LoadRuntime(key string) ([]byte, bool, error) {
	value, ok := f.keys[key]
	return []byte(value), ok, nil
}

func (f *fakeRuntime) AcquireRuntime(key string, _ time.Duration) (bool, error) {
	if _, ok := f.keys[key]; ok {
		return false, nil
	}
	f.keys[key] = "1"
	return true, nil
}

func (f *fakeRuntime) DeleteRuntime(key string) error {
	delete(f.keys, key)
	return nil
}

func (f *fakeRuntime) DeleteRuntimePrefix(prefix string) error {
	for key := range f.keys {
		if strings.HasPrefix(key, prefix) {
			delete(f.keys, key)
		}
	}
	return nil
}

func (f *fakeRuntime) HasRuntimePrefix(prefix string) (bool, error) {
	for key := range f.keys {
		if strings.HasPrefix(key, prefix) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeRuntime) ScanRuntime(prefix string, fn func(key, value []byte) bool) error {
	for key, value := range f.keys {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		if !fn([]byte(key), []byte(value)) {
			break
		}
	}
	return nil
}

func TestRuntimeSetAndGet(t *testing.T) {
	t.Parallel()

	store := newFakeRuntime()
	runtime := NewRuntime(store)

	if err := runtime.Set("service:key", []byte("value")); err != nil {
		t.Fatal("❌", err)
	}
	value, ok, err := runtime.Get("service:key")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || !bytes.Equal(value, []byte("value")) {
		t.Fatalf("❌ Get = (%q, %v), want (value, true)", value, ok)
	}

	if _, ok, err := runtime.Get("service:missing"); err != nil || ok {
		t.Fatalf("❌ Get missing = (_, %v, %v), want (_, false, nil)", ok, err)
	}
}

func TestRuntimePrefixes(t *testing.T) {
	t.Parallel()

	store := newFakeRuntime()
	runtime := NewRuntime(store)
	if err := runtime.Set("service:one:start", []byte("1")); err != nil {
		t.Fatal("❌", err)
	}
	if err := runtime.Set("service:one:stats", []byte("2")); err != nil {
		t.Fatal("❌", err)
	}
	if err := runtime.Set("other:key", []byte("3")); err != nil {
		t.Fatal("❌", err)
	}

	if ok, err := runtime.HasPrefix("service:"); err != nil || !ok {
		t.Fatalf("❌ HasPrefix = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := runtime.HasPrefix("missing:"); err != nil || ok {
		t.Fatalf("❌ HasPrefix = (%v, %v), want (false, nil)", ok, err)
	}

	var keys [][]byte
	if err := runtime.Scan("service:", func(key, _ []byte) bool {
		keys = append(keys, append([]byte(nil), key...))
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(keys) != 2 {
		t.Fatalf("❌ Scan keys = %q, want two service keys", keys)
	}

	if err := runtime.DeletePrefix("service:one:"); err != nil {
		t.Fatal("❌", err)
	}
	if ok, err := runtime.HasPrefix("service:one:"); err != nil || ok {
		t.Fatalf("❌ HasPrefix = (%v, %v), want (false, nil) after DeletePrefix", ok, err)
	}
	if ok, err := runtime.HasPrefix("service:"); err != nil || ok {
		t.Fatalf("❌ HasPrefix = (%v, %v), want (false, nil) after deleting the only service", ok, err)
	}
}

func TestRuntimeMarkStartedKeepsOriginalTime(t *testing.T) {
	t.Parallel()

	store := newFakeRuntime()
	runtime := NewRuntime(store)

	if err := runtime.MarkStarted("service:one:start"); err != nil {
		t.Fatal("❌", err)
	}
	started, ok := runtime.StartedAt("service:one:start")
	if !ok || started.IsZero() {
		t.Fatal("❌ StartedAt did not return the marked time")
	}
	first := store.keys["service:one:start"]

	if err := runtime.MarkStarted("service:one:start"); err != nil {
		t.Fatal("❌", err)
	}
	if got := store.keys["service:one:start"]; got != first {
		t.Fatalf("❌ MarkStarted changed the start from %q to %q", first, got)
	}

	if _, ok := runtime.StartedAt("service:missing:start"); ok {
		t.Fatal("❌ StartedAt reported a missing start")
	}
}

func TestRuntimeAcquireAndRelease(t *testing.T) {
	t.Parallel()

	store := newFakeRuntime()
	runtime := NewRuntime(store)

	ok, err := runtime.Acquire("sweeper:lock", time.Minute)
	if err != nil || !ok {
		t.Fatalf("❌ Acquire = (%v, %v), want (true, nil)", ok, err)
	}
	ok, err = runtime.Acquire("sweeper:lock", time.Minute)
	if err != nil || ok {
		t.Fatalf("❌ second Acquire = (%v, %v), want (false, nil)", ok, err)
	}

	if err := runtime.Release("sweeper:lock"); err != nil {
		t.Fatal("❌", err)
	}
	ok, err = runtime.Acquire("sweeper:lock", time.Minute)
	if err != nil || !ok {
		t.Fatalf("❌ Acquire after Release = (%v, %v), want (true, nil)", ok, err)
	}
}
