package lima_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── KeyedLock ──────────────────────────────────────────────────────────────

func TestNewKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	if mutex == nil {
		t.Fatal("NewKeyedLock() returned nil")
	}

	if mutex.Children == nil {
		t.Error("NewKeyedLock() Children is nil")
	}

	if mutex.RefCount == nil {
		t.Error("NewKeyedLock() RefCount is nil")
	}

	if len(mutex.Children) != 0 {
		t.Errorf("NewKeyedLock() Children length = %d, want 0", len(mutex.Children))
	}

	if len(mutex.RefCount) != 0 {
		t.Errorf("NewKeyedLock() RefCount length = %d, want 0", len(mutex.RefCount))
	}
}

// ── lockHomeInstance ────────────────────────────────────────────────────────

func TestLockHomeInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	lima.LockHomeInstanceFunc(mutex, "home1", testLockInstance)
	lima.UnlockHomeInstanceFunc(mutex, "home1", testLockInstance)
}

func TestLockHomeInstance_EmptyHome(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	lima.LockHomeInstanceFunc(mutex, "", testLockInstance)
	lima.UnlockHomeInstanceFunc(mutex, "", testLockInstance)
}

func TestLockHomeInstance_MultipleKeys(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	lima.LockHomeInstanceFunc(mutex, "home1", testLockInstance)
	lima.UnlockHomeInstanceFunc(mutex, "home1", testLockInstance)

	lima.LockHomeInstanceFunc(mutex, "home2", "instance2")
	lima.UnlockHomeInstanceFunc(mutex, "home2", "instance2")
}

func TestLockHomeInstance_SeparateKeys(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	// Lock/unlock key A, then lock/unlock key B — no interference.
	lima.LockHomeInstanceFunc(mutex, "homeA", testLockInstance)
	lima.UnlockHomeInstanceFunc(mutex, "homeA", testLockInstance)

	lima.LockHomeInstanceFunc(mutex, "homeB", testLockInstance)
	lima.UnlockHomeInstanceFunc(mutex, "homeB", testLockInstance)
}

// ── Concurrency ─────────────────────────────────────────────────────────────

func TestKeyedLock_MutualExclusion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	var maxConcurrent atomic.Int64

	var current atomic.Int64

	var waitGroup sync.WaitGroup

	const goroutines = 10

	const iterations = 20

	for range goroutines {
		waitGroup.Go(func() {
			for range iterations {
				lima.LockHomeInstanceFunc(mutex, "home1", testLockInstance)

				c := current.Add(1)

				if c > maxConcurrent.Load() {
					maxConcurrent.Store(c)
				}

				time.Sleep(time.Millisecond)

				current.Add(-1)

				lima.UnlockHomeInstanceFunc(mutex, "home1", testLockInstance)
			}
		})
	}

	waitGroup.Wait()

	if maxConcurrent.Load() != 1 {
		t.Errorf("Max concurrent = %d, want 1", maxConcurrent.Load())
	}
}

func TestKeyedLock_KeyAExclusive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testKeyExclusive(t, lima.NewKeyedLock(), "homeA", "instanceA",
		&atomic.Int64{}, &atomic.Int64{})
}

func TestKeyedLock_KeyBExclusive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testKeyExclusive(t, lima.NewKeyedLock(), "homeB", "instanceB",
		&atomic.Int64{}, &atomic.Int64{})
}

func testKeyExclusive(t *testing.T, mutex *lima.KeyedLock, home, name string,
	maxConc, curr *atomic.Int64,
) {
	t.Helper()

	var waitGroup sync.WaitGroup

	for range 5 {
		waitGroup.Go(func() {
			for range 20 {
				lima.LockHomeInstanceFunc(mutex, home, name)

				c := curr.Add(1)

				if c > maxConc.Load() {
					maxConc.Store(c)
				}

				time.Sleep(time.Millisecond)

				curr.Add(-1)

				lima.UnlockHomeInstanceFunc(mutex, home, name)
			}
		})
	}

	waitGroup.Wait()

	if maxConc.Load() != 1 {
		t.Errorf("Max concurrent = %d, want 1", maxConc.Load())
	}
}

func TestKeyedLock_RefcountReuse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	var lockCount atomic.Int64

	var waitGroup sync.WaitGroup

	for range 5 {
		waitGroup.Go(func() {
			lima.LockHomeInstanceFunc(mutex, "home1", testLockInstance)

			lockCount.Add(1)

			time.Sleep(10 * time.Millisecond)

			lima.UnlockHomeInstanceFunc(mutex, "home1", testLockInstance)
		})
	}

	waitGroup.Wait()

	// After all goroutines finish, lockCount should be 5 (each acquired the lock).
	if lockCount.Load() != 5 {
		t.Errorf("lockCount = %d, want 5", lockCount.Load())
	}
}

// ── lockKey ─────────────────────────────────────────────────────────────────

func TestLockKey(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		home   string
		name   string
		expect string
	}{
		{home: "home1", name: testLockInstance, expect: "home1:" + testLockInstance},
		{home: "", name: testLockInstance, expect: testLockInstance},
		{home: "h", name: "i", expect: "h:i"},
	}

	for _, testCase := range tests {
		got := lima.LockKeyFunc(testCase.home, testCase.name)

		if got != testCase.expect {
			t.Errorf("LockKeyFunc(%q, %q) = %q, want %q",
				testCase.home, testCase.name, got, testCase.expect)
		}
	}
}

// ── Lock / Unlock ───────────────────────────────────────────────────────────

func TestKeyedLock_LockUnlock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	mutex.Lock("key1")
	mutex.Unlock("key1")
}

func TestKeyedLock_LockUnlock_MultipleKeys(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	mutex.Lock("keyA")
	mutex.Unlock("keyA")

	mutex.Lock("keyB")
	mutex.Unlock("keyB")
}

// ── AwaitSharedSetup ────────────────────────────────────────────────────────

func TestAwaitSharedSetup(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	var order []string

	var lockMux sync.Mutex

	// Run two AwaitSharedSetup calls sequentially.
	err := lima.AwaitSharedSetup(mutex, "_home", "inst1", func() error {
		lockMux.Lock()

		order = append(order, "inst1-start")

		lockMux.Unlock()

		time.Sleep(10 * time.Millisecond)

		lockMux.Lock()

		order = append(order, "inst1-end")

		lockMux.Unlock()

		return nil
	})
	if err != nil {
		t.Fatalf("AwaitSharedSetup() error = %v", err)
	}

	err = lima.AwaitSharedSetup(mutex, "_home", "inst2", func() error {
		lockMux.Lock()

		order = append(order, "inst2-start")

		lockMux.Unlock()

		lockMux.Lock()

		order = append(order, "inst2-end")

		lockMux.Unlock()

		return nil
	})
	if err != nil {
		t.Fatalf("AwaitSharedSetup() error = %v", err)
	}

	if len(order) != 4 {
		t.Errorf("order = %v, want [inst1-start inst1-end inst2-start inst2-end] or vice versa", order)
	}
}

func TestAwaitSharedSetup_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedLock()

	err := lima.AwaitSharedSetup(mutex, "_home", "inst1", func() error {
		return errTestFail
	})
	if !errors.Is(err, errTestFail) {
		t.Fatalf("AwaitSharedSetup() error = %v, want %v", err, errTestFail)
	}
}
