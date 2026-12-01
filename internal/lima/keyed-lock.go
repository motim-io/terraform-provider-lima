package lima

import (
	"sync"
)

// KeyedLock provides keyed mutual exclusion for Lima operations.
// Locks are ordered: home → instance → disk to prevent deadlocks.
type KeyedLock struct {
	Parent   sync.Mutex
	Children map[string]*sync.Mutex
	RefCount map[string]int
}

// KeyedLockOptions holds configuration for the keyed mutex.
type KeyedLockOptions struct {
	// DefaultSharedSetupKey is the home-wide lock key used for one-time SSH keypair setup.
	DefaultSharedSetupKey string
}

// NewKeyedLock creates a new KeyedLock.
func NewKeyedLock() *KeyedLock {
	return &KeyedLock{
		Parent:   sync.Mutex{},
		Children: make(map[string]*sync.Mutex),
		RefCount: make(map[string]int),
	}
}

// LockHomeInstance locks home and instance keys in order.
func (km *KeyedLock) LockHomeInstance(home, instance string) {
	km.Lock(LockKey(home, instance))
}

// UnlockHomeInstance unlocks in reverse order.
func (km *KeyedLock) UnlockHomeInstance(home, instance string) {
	km.Unlock(LockKey(home, instance))
}

// LockKey combines home and name into a single lock key.
func LockKey(home, name string) string {
	if home == "" {
		return name
	}

	return home + ":" + name
}

// Lock locks the key, creating it if necessary.
func (km *KeyedLock) Lock(key string) {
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

// Unlock unlocks the key, destroying it when no longer needed.
func (km *KeyedLock) Unlock(key string) {
	km.Parent.Lock()

	childLock, exists := km.Children[key]
	if c, ok := km.RefCount[key]; ok {
		c--

		km.RefCount[key] = c
		if c == 0 {
			delete(km.Children, key)
			delete(km.RefCount, key)
		}
	}

	km.Parent.Unlock()

	if exists {
		childLock.Unlock()
	}
}

// AwaitSharedSetup serializes concurrent creates that race on Lima's
// shared SSH keypair generation at <LIMA_HOME>/_config/user.
//
// Lock order: home → per-instance. The home lock is held for the entire
// duration of the first create (which generates the keypair). Once it
// completes, the home lock is released and all subsequent creates proceed
// concurrently under their per-instance locks only.
func AwaitSharedSetup(mutex SharedSetupLock, sharedKey, name string, operation func() error) error {
	// Acquire the home-wide lock first to protect SSH keypair generation.
	mutex.Lock(sharedKey)
	// Release the home lock after the first create completes (see unlock
	// below). Meanwhile, acquire the per-instance lock.
	defer func() {
		mutex.Unlock(sharedKey)
	}()

	mutex.Lock(name)
	defer mutex.Unlock(name)

	return operation()
}
