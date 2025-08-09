package cache

import (
	"container/list"
	"sync"
	"time"
)

type entry[K comparable, V any] struct {
	key     K
	value   V
	touched time.Time
}

type LRU[K comparable, V any] struct {
	mu       sync.Mutex
	maxItems int
	ttl      time.Duration
	ll       *list.List
	table    map[K]*list.Element
}

func NewLRU[K comparable, V any](maxItems int, ttl time.Duration) *LRU[K, V] {
	if maxItems <= 0 {
		maxItems = 1
	}
	return &LRU[K, V]{
		maxItems: maxItems,
		ttl:      ttl,
		ll:       list.New(),
		table:    make(map[K]*list.Element),
	}
}

func (l *LRU[K, V]) Get(key K) (V, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	ele, ok := l.table[key]
	if !ok {
		var zero V
		return zero, false
	}
	ent := ele.Value.(*entry[K, V])

	// TTL check
	if l.ttl > 0 && time.Since(ent.touched) > l.ttl {
		l.removeElement(ele)
		var zero V
		return zero, false
	}

	// Move to front (most recently used)
	ent.touched = time.Now()
	l.ll.MoveToFront(ele)
	return ent.value, true
}

func (l *LRU[K, V]) Put(key K, value V) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if ele, ok := l.table[key]; ok {
		ent := ele.Value.(*entry[K, V])
		ent.value = value
		ent.touched = time.Now()
		l.ll.MoveToFront(ele)
		return
	}

	ent := &entry[K, V]{key: key, value: value, touched: time.Now()}
	ele := l.ll.PushFront(ent)
	l.table[key] = ele

	if l.ll.Len() > l.maxItems {
		l.removeOldest()
	}
}

func (l *LRU[K, V]) removeOldest() {
	if tail := l.ll.Back(); tail != nil {
		l.removeElement(tail)
	}
}

func (l *LRU[K, V]) removeElement(ele *list.Element) {
	l.ll.Remove(ele)
	ent := ele.Value.(*entry[K, V])
	delete(l.table, ent.key)
}
