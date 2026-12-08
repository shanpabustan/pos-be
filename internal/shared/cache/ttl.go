// Package cache is a tiny in-process TTL cache. It exists for the hot path
// "resolve membership -> permissions + location scope" so that every request
// doesn't pay an extra query. Swap it for Redis when you run many replicas
// and need instant cross-instance invalidation.
package cache

import (
	"sync"
	"time"
)

type entry[V any] struct {
	val V
	exp time.Time
}

type TTL[K comparable, V any] struct {
	mu   sync.RWMutex
	ttl  time.Duration
	data map[K]entry[V]
}

func NewTTL[K comparable, V any](ttl time.Duration) *TTL[K, V] {
	c := &TTL[K, V]{ttl: ttl, data: make(map[K]entry[V])}
	if ttl > 0 {
		go c.janitor()
	}
	return c
}

func (c *TTL[K, V]) Get(k K) (V, bool) {
	c.mu.RLock()
	e, ok := c.data[k]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.exp) {
		var zero V
		return zero, false
	}
	return e.val, true
}

func (c *TTL[K, V]) Set(k K, v V) {
	if c.ttl <= 0 {
		return
	}
	c.mu.Lock()
	c.data[k] = entry[V]{val: v, exp: time.Now().Add(c.ttl)}
	c.mu.Unlock()
}

func (c *TTL[K, V]) Delete(k K) {
	c.mu.Lock()
	delete(c.data, k)
	c.mu.Unlock()
}

// DeleteFunc removes every key for which match returns true.
func (c *TTL[K, V]) DeleteFunc(match func(K) bool) {
	c.mu.Lock()
	for k := range c.data {
		if match(k) {
			delete(c.data, k)
		}
	}
	c.mu.Unlock()
}

func (c *TTL[K, V]) janitor() {
	t := time.NewTicker(c.ttl)
	defer t.Stop()
	for range t.C {
		now := time.Now()
		c.mu.Lock()
		for k, e := range c.data {
			if now.After(e.exp) {
				delete(c.data, k)
			}
		}
		c.mu.Unlock()
	}
}
