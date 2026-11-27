package cache

import (
	"sync"
	"testing"
)

func TestCacheSetAndGet(t *testing.T) {
	t.Parallel()

	c := NewCache[string, int](0)
	c.Set("a", 1)
	c.Set("b", 2)

	got, ok := c.Get("a")
	if !ok || got != 1 {
		t.Fatalf("❌ Get(a) = %d, %v, want 1, true", got, ok)
	}

	got, ok = c.Get("b")
	if !ok || got != 2 {
		t.Fatalf("❌ Get(b) = %d, %v, want 2, true", got, ok)
	}
}

func TestCacheGetMissingKey(t *testing.T) {
	t.Parallel()

	c := NewCache[string, int](0)
	if got, ok := c.Get("missing"); ok || got != 0 {
		t.Fatalf("❌ Get(missing) = %d, %v, want 0, false", got, ok)
	}
}

func TestCacheSetOverwrites(t *testing.T) {
	t.Parallel()

	c := NewCache[string, int](0)
	c.Set("a", 1)
	c.Set("a", 2)

	got, ok := c.Get("a")
	if !ok || got != 2 {
		t.Fatalf("❌ Get(a) = %d, %v, want 2, true", got, ok)
	}
}

func TestCacheDelete(t *testing.T) {
	t.Parallel()

	c := NewCache[string, int](0)
	c.Set("a", 1)
	c.Delete("a")

	if got, ok := c.Get("a"); ok || got != 0 {
		t.Fatalf("❌ Get(a) after Delete = %d, %v, want 0, false", got, ok)
	}

	c.Delete("missing")
}

func TestCacheLimitEvicts(t *testing.T) {
	t.Parallel()

	c := NewCache[int, int](2)
	c.Set(1, 1)
	c.Set(2, 2)
	c.Set(3, 3)

	if got, ok := c.Get(3); !ok || got != 3 {
		t.Fatalf("❌ Get(3) = %d, %v, want 3, true", got, ok)
	}

	entries := 0
	for k := 1; k <= 3; k++ {
		if _, ok := c.Get(k); ok {
			entries++
		}
	}
	if entries != 2 {
		t.Fatalf("❌ cache keeps %d entries, want 2", entries)
	}
}

func TestCacheConcurrentAccess(t *testing.T) {
	t.Parallel()

	c := NewCache[int, int](0)

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for k := range 100 {
				c.Set(k, i)
				_, _ = c.Get(k)
			}
		}(i)
	}
	wg.Wait()

	got, ok := c.Get(42)
	if !ok || got < 0 || got > 15 {
		t.Fatalf("❌ Get(42) = %d, %v, want a value written by one of the goroutines", got, ok)
	}
}
