package cache

import "sync"

// Cache is a concurrency-safe map with an optional entry limit. When the limit
// is positive, adding a key to a full cache evicts an arbitrary entry.
type Cache[K comparable, V any] struct {
	store map[K]V
	mu    sync.RWMutex
	limit int
}

// NewCache returns an empty cache. A positive limit bounds the number of
// entries; zero means no limit.
func NewCache[K comparable, V any](limit int) *Cache[K, V] {
	return &Cache[K, V]{
		store: make(map[K]V),
		limit: limit,
	}
}

func (c *Cache[K, V]) Set(k K, v V) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.store[k]; !ok && c.limit > 0 && len(c.store) >= c.limit {
		for old := range c.store {
			delete(c.store, old)
			break
		}
	}
	c.store[k] = v
}

func (c *Cache[K, V]) Get(k K) (V, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	v, ok := c.store[k]
	return v, ok
}

// Delete removes the entry for k. A missing key is not an error.
func (c *Cache[K, V]) Delete(k K) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.store, k)
}
