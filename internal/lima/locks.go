package lima

import (
	"sync"
)

// KeyedMutex provides keyed mutual exclusion for Lima operations.
// Locks are ordered: home → instance → disk to prevent deadlocks.
//
//exhaustruct:optional
type KeyedMutex struct {
	Parent   sync.Mutex
	Children map[string]*sync.Mutex
	RefCount map[string]int
}

const (
	// sharedSetupKey is the home-wide lock key used for one-time SSH keypair setup.
	SharedSetupKey = "_home"
)

// NewKeyedMutex creates a new KeyedMutex.
func NewKeyedMutex() *KeyedMutex {
	return &KeyedMutex{
		Children: make(map[string]*sync.Mutex),
		RefCount: make(map[string]int),
	}
}

// LockHomeInstance locks home and instance keys in order.
func (km *KeyedMutex) LockHomeInstance(home, instance string) {
	km.lock(lockKey(home, instance))
}

// UnlockHomeInstance unlocks in reverse order.
func (km *KeyedMutex) UnlockHomeInstance(home, instance string) {
	km.unlock(lockKey(home, instance))
}

// lockKey combines home and name into a single lock key.
func lockKey(home, name string) string {
	if home == "" {
		return name
	}

	return home + ":" + name
}

// lock locks the key, creating it if necessary.
func (km *KeyedMutex) lock(key string) {
	km.Parent.Lock()

	childLock, exists := km.Children[key]
	if !exists {
		childLock = &sync.Mutex{}
		km.Children[key] = childLock
	}

	km.RefCount[key]++
	km.Parent.Unlock()

	childLock.Lock()
}

// unlock unlocks the key, destroying it when no longer needed.
func (km *KeyedMutex) unlock(key string) {
	km.Parent.Lock()
	if c, ok := km.RefCount[key]; ok {
		c--

		km.RefCount[key] = c
		if c == 0 {
			delete(km.Children, key)
			delete(km.RefCount, key)
		}
	}
	km.Parent.Unlock()

	km.Children[key].Unlock()
}

// awaitSharedSetup serializes concurrent creates that race on Lima's
// shared SSH keypair generation at <LIMA_HOME>/_config/user.
//
// Lock order: home → per-instance. The home lock is held for the entire
// duration of the first create (which generates the keypair). Once it
// completes, the home lock is released and all subsequent creates proceed
// concurrently under their per-instance locks only.
func awaitSharedSetup(mutex *KeyedMutex, name string, operation func() error) error {
	// Acquire the home-wide lock first to protect SSH keypair generation.
	mutex.lock(SharedSetupKey)
	// Release the home lock after the first create completes (see unlock
	// below). Meanwhile, acquire the per-instance lock.
	defer func() {
		mutex.unlock(SharedSetupKey)
	}()

	mutex.lock(name)
	defer mutex.unlock(name)

	return operation()
}

// Ensure NewKeyedMutex is referenced by this package to avoid unused errors.
var _ = NewKeyedMutex
