package search

import (
	"sync"
)

// defaultQueryCapacity is how many query embeddings the cache holds.
const defaultQueryCapacity = 256

type cacheKey struct {
	recipe string
	query  string
}

type cacheEntry struct {
	prev   *cacheEntry
	next   *cacheEntry
	key    cacheKey
	vector []float32
}

// queryCache holds the vectors of the queries embedded before, by recipe, in memory.
type queryCache struct {
	mu       sync.Mutex
	capacity int
	entries  map[cacheKey]*cacheEntry
	head     *cacheEntry
	tail     *cacheEntry
}

// newQueryCache creates an LRU cache with the capacity given.
func newQueryCache(capacity int) *queryCache {
	if capacity <= 0 {
		capacity = defaultQueryCapacity
	}
	return &queryCache{
		mu:       sync.Mutex{},
		capacity: capacity,
		entries:  make(map[cacheKey]*cacheEntry, capacity),
		head:     nil,
		tail:     nil,
	}
}

func (c *queryCache) Get(recipe, query string) ([]float32, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	k := cacheKey{recipe: recipe, query: query}
	entry, ok := c.entries[k]
	if !ok {
		return nil, false
	}
	c.moveToFront(entry)
	return entry.vector, true
}

func (c *queryCache) Put(recipe, query string, vector []float32) {
	if c == nil || len(vector) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	k := cacheKey{recipe: recipe, query: query}
	if entry, ok := c.entries[k]; ok {
		c.moveToFront(entry)
		entry.vector = vector
		return
	}

	if len(c.entries) >= c.capacity && c.tail != nil {
		old := c.tail
		c.remove(old)
		delete(c.entries, old.key)
	}

	entry := &cacheEntry{prev: nil, next: nil, key: k, vector: vector}
	c.pushFront(entry)
	c.entries[k] = entry
}

// Count returns how many entries the cache holds.
func (c *queryCache) Count() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *queryCache) moveToFront(e *cacheEntry) {
	if c.head == e {
		return
	}
	c.remove(e)
	c.pushFront(e)
}

func (c *queryCache) pushFront(e *cacheEntry) {
	e.prev = nil
	e.next = c.head
	if c.head != nil {
		c.head.prev = e
	}
	c.head = e
	if c.tail == nil {
		c.tail = e
	}
}

func (c *queryCache) remove(e *cacheEntry) {
	if e.prev != nil {
		e.prev.next = e.next
	} else {
		c.head = e.next
	}
	if e.next != nil {
		e.next.prev = e.prev
	} else {
		c.tail = e.prev
	}
	e.prev = nil
	e.next = nil
}
