// Package cache is a small in-memory TTL cache with a total cost budget (FIFO eviction).
package cache

import (
	"container/list"
	"sync"
	"time"
)

type entry[V any] struct {
	key  string
	val  V
	exp  time.Time
	cost int64
}

type Cache[V any] struct {
	mu      sync.Mutex
	items   map[string]*list.Element
	order   *list.List
	cost    int64
	maxCost int64
	costOf  func(V) int64
}

// New creates a cache holding at most maxCost in total. costOf nil means every entry costs 1.
func New[V any](maxCost int64, costOf func(V) int64) *Cache[V] {
	if costOf == nil {
		costOf = func(V) int64 { return 1 }
	}
	return &Cache[V]{items: map[string]*list.Element{}, order: list.New(), maxCost: maxCost, costOf: costOf}
}

func (c *Cache[V]) Get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		e := el.Value.(*entry[V])
		if time.Now().Before(e.exp) {
			return e.val, true
		}
		c.remove(el)
	}
	var zero V
	return zero, false
}

func (c *Cache[V]) Set(key string, v V, ttl time.Duration) {
	cost := c.costOf(v)
	if cost > c.maxCost {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.remove(el)
	}
	c.items[key] = c.order.PushBack(&entry[V]{key, v, time.Now().Add(ttl), cost})
	c.cost += cost
	for c.cost > c.maxCost {
		c.remove(c.order.Front())
	}
}

func (c *Cache[V]) remove(el *list.Element) {
	e := c.order.Remove(el).(*entry[V])
	delete(c.items, e.key)
	c.cost -= e.cost
}
