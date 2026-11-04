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

// errTestFail is a static sentinel error for test scenarios.
var errTestFail = errors.New("test fail")

// lockTestInstance is the shared instance name used in locks tests.
const lockTestInstance = "instance1"

// ── KeyedMutex ──────────────────────────────────────────────────────────────

func TestNewKeyedMutex(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	if mutex == nil {
		t.Fatal("NewKeyedMutex() returned nil")
	}

	if mutex.Children == nil {
		t.Error("NewKeyedMutex() Children is nil")
	}

	if mutex.RefCount == nil {
		t.Error("NewKeyedMutex() RefCount is nil")
	}

	if len(mutex.Children) != 0 {
		t.Errorf("NewKeyedMutex() Children length = %d, want 0", len(mutex.Children))
	}

	if len(mutex.RefCount) != 0 {
		t.Errorf("NewKeyedMutex() RefCount length = %d, want 0", len(mutex.RefCount))
	}
}

// ── LockHomeInstance ────────────────────────────────────────────────────────

func TestLockHomeInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	mutex.LockHomeInstance("home1", lockTestInstance)
	mutex.UnlockHomeInstance("home1", lockTestInstance)
}

func TestLockHomeInstance_EmptyHome(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	mutex.LockHomeInstance("", lockTestInstance)
	mutex.UnlockHomeInstance("", lockTestInstance)
}

func TestLockHomeInstance_MultipleKeys(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	mutex.LockHomeInstance("home1", lockTestInstance)
	mutex.UnlockHomeInstance("home1", lockTestInstance)

	mutex.LockHomeInstance("home2", "instance2")
	mutex.UnlockHomeInstance("home2", "instance2")
}

func TestLockHomeInstance_SeparateKeys(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	// Lock/unlock key A, then lock/unlock key B — no interference.
	mutex.LockHomeInstance("homeA", lockTestInstance)
	mutex.UnlockHomeInstance("homeA", lockTestInstance)

	mutex.LockHomeInstance("homeB", lockTestInstance)
	mutex.UnlockHomeInstance("homeB", lockTestInstance)
}

// ── Concurrency ─────────────────────────────────────────────────────────────

func TestKeyedMutex_MutualExclusion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	var maxConcurrent atomic.Int64

	var current atomic.Int64

	var waitGroup sync.WaitGroup

	const goroutines = 10

	const iterations = 20

	for range goroutines {
		waitGroup.Go(func() {
			for range iterations {
				mutex.LockHomeInstance("home1", lockTestInstance)

				c := current.Add(1)

				if c > maxConcurrent.Load() {
					maxConcurrent.Store(c)
				}

				time.Sleep(time.Millisecond)

				current.Add(-1)

				mutex.UnlockHomeInstance("home1", lockTestInstance)
			}
		})
	}

	waitGroup.Wait()

	if maxConcurrent.Load() != 1 {
		t.Errorf("Max concurrent = %d, want 1", maxConcurrent.Load())
	}
}

func TestKeyedMutex_KeyAExclusive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testKeyExclusive(t, lima.NewKeyedMutex(), "homeA", "instanceA",
		&atomic.Int64{}, &atomic.Int64{})
}

func TestKeyedMutex_KeyBExclusive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testKeyExclusive(t, lima.NewKeyedMutex(), "homeB", "instanceB",
		&atomic.Int64{}, &atomic.Int64{})
}

func testKeyExclusive(t *testing.T, mutex *lima.KeyedMutex, home, name string,
	maxConc, curr *atomic.Int64,
) {
	t.Helper()

	var waitGroup sync.WaitGroup

	for range 5 {
		waitGroup.Go(func() {
			for range 20 {
				mutex.LockHomeInstance(home, name)

				c := curr.Add(1)

				if c > maxConc.Load() {
					maxConc.Store(c)
				}

				time.Sleep(time.Millisecond)

				curr.Add(-1)

				mutex.UnlockHomeInstance(home, name)
			}
		})
	}

	waitGroup.Wait()

	if maxConc.Load() != 1 {
		t.Errorf("Max concurrent = %d, want 1", maxConc.Load())
	}
}

func TestKeyedMutex_RefcountReuse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	var lockCount atomic.Int64

	var waitGroup sync.WaitGroup

	for range 5 {
		waitGroup.Go(func() {
			mutex.LockHomeInstance("home1", lockTestInstance)

			lockCount.Add(1)

			time.Sleep(10 * time.Millisecond)

			mutex.UnlockHomeInstance("home1", lockTestInstance)
		})
	}

	waitGroup.Wait()

	// After all goroutines finish, lockCount should be 5 (each acquired the lock).
	if lockCount.Load() != 5 {
		t.Errorf("lockCount = %d, want 5", lockCount.Load())
	}
}

// ── LockKey ─────────────────────────────────────────────────────────────────

func TestLockKey(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		home   string
		name   string
		expect string
	}{
		{home: "home1", name: lockTestInstance, expect: "home1:" + lockTestInstance},
		{home: "", name: lockTestInstance, expect: lockTestInstance},
		{home: "h", name: "i", expect: "h:i"},
	}

	for _, testCase := range tests {
		got := lima.LockKey(testCase.home, testCase.name)

		if got != testCase.expect {
			t.Errorf("LockKey(%q, %q) = %q, want %q",
				testCase.home, testCase.name, got, testCase.expect)
		}
	}
}

// ── Lock / Unlock ───────────────────────────────────────────────────────────

func TestKeyedMutex_LockUnlock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	mutex.Lock("key1")
	mutex.Unlock("key1")
}

func TestKeyedMutex_LockUnlock_MultipleKeys(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

	mutex.Lock("keyA")
	mutex.Unlock("keyA")

	mutex.Lock("keyB")
	mutex.Unlock("keyB")
}

// ── AwaitSharedSetup ────────────────────────────────────────────────────────

func TestAwaitSharedSetup(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mutex := lima.NewKeyedMutex()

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

	mutex := lima.NewKeyedMutex()

	err := lima.AwaitSharedSetup(mutex, "_home", "inst1", func() error {
		return errTestFail
	})
	if !errors.Is(err, errTestFail) {
		t.Fatalf("AwaitSharedSetup() error = %v, want %v", err, errTestFail)
	}
}
