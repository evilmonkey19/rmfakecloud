package search

import (
	"context"
	"sync"
	"time"
)

type cacheEntry struct {
	key      string
	index    *Index
	err      error
	ready    bool
	done     chan struct{}
	lastUsed int64
	size     int
}

// Manager builds indexes lazily in the background and caches them with
// bounded memory and concurrency.
type Manager struct {
	workers    chan struct{}
	timeout    time.Duration
	maxEntries int
	maxBytes   int

	mu      sync.Mutex
	entries map[string]*cacheEntry
	total   int
	seq     int64
}

// NewManager creates a bounded background index manager.
func NewManager(workers, maxEntries, maxBytes int, timeout time.Duration) *Manager {
	if workers < 1 {
		workers = 1
	}
	if maxEntries < 1 {
		maxEntries = 32
	}
	if maxBytes < 1 {
		maxBytes = 8 << 20
	}
	if timeout <= 0 {
		timeout = DefaultTimeLimit
	}
	return &Manager{
		workers:    make(chan struct{}, workers),
		timeout:    timeout,
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		entries:    make(map[string]*cacheEntry),
	}
}

// LookupOrStart returns a ready index or starts a background build and returns
// the channel that closes when it is done.
func (m *Manager) LookupOrStart(key string, build func(context.Context) (*Index, error)) (*Index, <-chan struct{}) {
	m.mu.Lock()
	if e, ok := m.entries[key]; ok {
		m.seq++
		e.lastUsed = m.seq
		if e.ready {
			idx := e.index
			m.mu.Unlock()
			return idx, nil
		}
		done := e.done
		m.mu.Unlock()
		return nil, done
	}
	e := &cacheEntry{key: key, done: make(chan struct{})}
	m.seq++
	e.lastUsed = m.seq
	m.entries[key] = e
	m.mu.Unlock()

	go func() {
		m.workers <- struct{}{}
		defer func() { <-m.workers }()
		ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
		defer cancel()
		idx, err := build(ctx)
		if idx == nil {
			idx = &Index{}
		}
		m.mu.Lock()
		e.index = idx
		e.err = err
		e.size = idx.Bytes()
		e.ready = true
		m.total += e.size
		close(e.done)
		m.evictLocked(key)
		m.mu.Unlock()
	}()
	return nil, e.done
}

func (m *Manager) evictLocked(keep string) {
	for len(m.entries) > m.maxEntries || m.total > m.maxBytes {
		var victim *cacheEntry
		for k, e := range m.entries {
			if k == keep || !e.ready {
				continue
			}
			if victim == nil || e.lastUsed < victim.lastUsed {
				victim = e
			}
		}
		if victim == nil {
			break
		}
		m.total -= victim.size
		delete(m.entries, victim.key)
	}
}

// Ready returns an already built index without starting work.
func (m *Manager) Ready(key string) *Index {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.entries[key]; ok && e.ready {
		m.seq++
		e.lastUsed = m.seq
		return e.index
	}
	return nil
}

// Wait waits for a pending build until ctx expires. It returns nil if the
// index is still not ready.
func (m *Manager) Wait(ctx context.Context, key string) *Index {
	if idx := m.Ready(key); idx != nil {
		return idx
	}
	m.mu.Lock()
	e, ok := m.entries[key]
	var done <-chan struct{}
	if ok {
		done = e.done
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	select {
	case <-done:
		return m.Ready(key)
	case <-ctx.Done():
		return nil
	}
}

// Stats returns the number of cached entries and their memory weight.
func (m *Manager) Stats() (entries int, bytes int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries), m.total
}

// Search waits for the index and searches it, returning pending=true when the
// time budget expired before the build finished.
func (m *Manager) Search(ctx context.Context, key string, build func(context.Context) (*Index, error), query string, limit int) (hits []Hit, pending bool) {
	idx, done := m.LookupOrStart(key, build)
	if idx == nil {
		select {
		case <-done:
			idx = m.Ready(key)
		case <-ctx.Done():
			return nil, true
		}
	}
	if idx == nil {
		return nil, true
	}
	return idx.Search(query, limit), false
}
