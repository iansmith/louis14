package text

import (
	"container/list"
	"iter"
)

// lruCache is a map that keeps its keys in the order of their last use, for a
// cache that drops the least recently used one: base::LRUCache
// (base/containers/lru_cache.h:43 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Its user shrinks it, as one that
// has to release what it drops needs. It is not safe for concurrent use.
type lruCache[K comparable, V any] struct {
	// entries are the *lruEntry[K, V], the most recently used first.
	entries list.List
	byKey   map[K]*list.Element
}

type lruEntry[K comparable, V any] struct {
	key   K
	value V
}

// Get returns the value of key, now the most recently used.
func (c *lruCache[K, V]) Get(key K) (value V, ok bool) {
	e, ok := c.byKey[key]
	if !ok {
		return value, false
	}
	c.entries.MoveToFront(e)
	return e.Value.(*lruEntry[K, V]).value, true
}

// Put adds key, which the cache does not hold, as the most recently used.
func (c *lruCache[K, V]) Put(key K, value V) {
	if c.byKey == nil {
		c.byKey = make(map[K]*list.Element)
	}
	c.byKey[key] = c.entries.PushFront(&lruEntry[K, V]{key, value})
}

// RemoveOldest removes the least recently used value and returns it, false
// when the cache is empty.
func (c *lruCache[K, V]) RemoveOldest() (value V, ok bool) {
	e := c.entries.Back()
	if e == nil {
		return value, false
	}
	oldest := c.entries.Remove(e).(*lruEntry[K, V])
	delete(c.byKey, oldest.key)
	return oldest.value, true
}

// Len is the number of keys.
func (c *lruCache[K, V]) Len() int { return len(c.byKey) }

// Values are the values, the most recently used first.
func (c *lruCache[K, V]) Values() iter.Seq[V] {
	return func(yield func(V) bool) {
		for e := c.entries.Front(); e != nil; e = e.Next() {
			if !yield(e.Value.(*lruEntry[K, V]).value) {
				return
			}
		}
	}
}
