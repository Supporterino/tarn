package oplock

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

// memory is the in-process Locker. A held key maps to a channel closed on release.
type memory struct {
	mu   sync.Mutex
	held map[string]chan struct{}
}

func newMemory() *memory {
	return &memory{held: make(map[string]chan struct{})}
}

// TryLock implements [Locker].
func (m *memory) TryLock(ctx context.Context, keys ...string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	keys = slices.Compact(slices.Sorted(slices.Values(keys)))
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range keys {
		if _, ok := m.held[k]; ok {
			return nil, ErrLocked
		}
	}
	return m.takeLocked(keys), nil
}

// Lock implements [Locker].
func (m *memory) Lock(ctx context.Context, key string) (func(), error) {
	for {
		m.mu.Lock()
		ch, ok := m.held[key]
		if !ok {
			release := m.takeLocked([]string{key})
			m.mu.Unlock()
			return release, nil
		}
		m.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, fmt.Errorf("lock %q: %w", key, ctx.Err())
		}
	}
}

// takeLocked marks keys held and returns their release. m.mu must be held.
func (m *memory) takeLocked(keys []string) func() {
	ch := make(chan struct{})
	for _, k := range keys {
		m.held[k] = ch
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			for _, k := range keys {
				delete(m.held, k)
			}
			close(ch)
		})
	}
}
