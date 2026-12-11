package kernel

import "sync"

type keyedLockEntry struct {
	mu   sync.Mutex
	refs int
}

// KeyedLocker provides per-user / per-resource mutexes without leaking unused map entries.
type KeyedLocker struct {
	mu      sync.Mutex
	entries map[string]*keyedLockEntry
}

func NewKeyedLocker() *KeyedLocker {
	return &KeyedLocker{entries: make(map[string]*keyedLockEntry)}
}

func (k *KeyedLocker) Lock(key string) func() {
	k.mu.Lock()
	entry, ok := k.entries[key]
	if !ok {
		entry = &keyedLockEntry{}
		k.entries[key] = entry
	}
	entry.refs++
	k.mu.Unlock()

	entry.mu.Lock()
	var once sync.Once
	return func() {
		once.Do(func() {
			entry.mu.Unlock()
			k.mu.Lock()
			entry.refs--
			if entry.refs <= 0 {
				delete(k.entries, key)
			}
			k.mu.Unlock()
		})
	}
}
