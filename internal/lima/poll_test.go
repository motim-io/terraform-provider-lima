package lima_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// errCheckFailed is a static error for test check failures.
var errCheckFailed = errors.New("check failed")

// stateStillWaiting is the expected state string for ongoing polls.
const stateStillWaiting = "still waiting"

// ── PollError ──────────────────────────────────────────────────────────────

func TestPollError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := &lima.PollError{
		Operation:     "test-op",
		LastState:     "running",
		Timeout:       5 * time.Minute,
		Elapsed:       4*time.Minute + 30*time.Second,
		LastAttemptAt: time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC),
	}

	msg := err.Error()

	if msg == "" {
		t.Fatal("PollError.Error() is empty")
	}

	if !strings.Contains(msg, "test-op") {
		t.Errorf("PollError.Error() = %q, want to contain %q", msg, "test-op")
	}

	if !strings.Contains(msg, "timed out") {
		t.Errorf("PollError.Error() = %q, want to contain %q", msg, "timed out")
	}

	if !strings.Contains(msg, "running") {
		t.Errorf("PollError.Error() = %q, want to contain %q", msg, "running")
	}

	if !strings.Contains(msg, "5m0s") {
		t.Errorf("PollError.Error() = %q, want to contain %q", msg, "5m0s")
	}
}

func TestPollError_ZeroValues(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := &lima.PollError{
		Operation:     "op",
		LastState:     "state",
		Timeout:       time.Minute,
		Elapsed:       30 * time.Second,
		LastAttemptAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
	}

	msg := err.Error()
	if msg == "" {
		t.Fatal("PollError.Error() is empty for zero values")
	}
}

// ── PollConstants ──────────────────────────────────────────────────────────

func TestPollConstants(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if lima.DefaultPollTimeout != 2*time.Minute {
		t.Errorf("DefaultPollTimeout = %v, want %v", lima.DefaultPollTimeout, 2*time.Minute)
	}

	if lima.DefaultRetries != 120 {
		t.Errorf("DefaultRetries = %d, want %d", lima.DefaultRetries, 120)
	}

	if lima.DefaultInitialDelay != time.Second {
		t.Errorf("DefaultInitialDelay = %v, want %v", lima.DefaultInitialDelay, time.Second)
	}

	if lima.DefaultMaxDelay != 5*time.Second {
		t.Errorf("DefaultMaxDelay = %v, want %v", lima.DefaultMaxDelay, 5*time.Second)
	}
}

// ── PollConfig ─────────────────────────────────────────────────────────────

func TestDefaultPollConfig_Defaults(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cfg := lima.DefaultPollConfig(nil)

	if cfg.Timeout != lima.DefaultPollTimeout {
		t.Errorf("Timeout = %v, want %v", cfg.Timeout, lima.DefaultPollTimeout)
	}

	if cfg.MaxRetries != lima.DefaultRetries {
		t.Errorf("MaxRetries = %d, want %d", cfg.MaxRetries, lima.DefaultRetries)
	}

	if cfg.InitialDelay != lima.DefaultInitialDelay {
		t.Errorf("InitialDelay = %v, want %v", cfg.InitialDelay, lima.DefaultInitialDelay)
	}

	if cfg.MaxDelay != lima.DefaultMaxDelay {
		t.Errorf("MaxDelay = %v, want %v", cfg.MaxDelay, lima.DefaultMaxDelay)
	}
}

func TestDefaultPollConfig_Overrides(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cfg := lima.DefaultPollConfig([]lima.PollOption{
		lima.WithTimeout(30 * time.Second),
		lima.WithRetries(50),
		lima.WithInitialDelay(500 * time.Millisecond),
	})

	if cfg.Timeout != 30*time.Second {
		t.Errorf("Timeout = %v, want %v", cfg.Timeout, 30*time.Second)
	}

	if cfg.MaxRetries != 50 {
		t.Errorf("MaxRetries = %d, want %d", cfg.MaxRetries, 50)
	}

	if cfg.InitialDelay != 500*time.Millisecond {
		t.Errorf("InitialDelay = %v, want %v", cfg.InitialDelay, 500*time.Millisecond)
	}
}

// ── Poll ───────────────────────────────────────────────────────────────────

func TestPoll_ImmediateSuccess(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	result, err := lima.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return true, "ready", nil
	})
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}

	if result != "ready" {
		t.Errorf("Poll() result = %q, want %q", result, "ready")
	}

	if callCount != 1 {
		t.Errorf("Poll() check called %d times, want 1", callCount)
	}
}

func TestPoll_ErrorFromCheck(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	result, err := lima.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return false, "pending", errCheckFailed
	})
	if err == nil {
		t.Fatal("Poll() expected error, got nil")
	}

	if !errors.Is(err, errCheckFailed) {
		t.Errorf("Poll() error = %v, want %v", err, errCheckFailed)
	}

	if result != "pending" {
		t.Errorf("Poll() result = %q, want %q", result, "pending")
	}

	if callCount != 1 {
		t.Errorf("Poll() check called %d times, want 1", callCount)
	}
}

func TestPoll_ContextCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	ctx, cancel := context.WithCancel(t.Context())

	_, err := lima.Poll(ctx, func(_ context.Context) (bool, string, error) {
		callCount++

		if callCount >= 2 {
			cancel()
		}

		return false, stateStillWaiting, nil
	})
	if err == nil {
		t.Fatal("Poll() expected error for cancelled context, got nil")
	}

	if !strings.Contains(err.Error(), "poll cancelled") {
		t.Errorf("Poll() error = %v, want to contain %q", err, "poll cancelled")
	}
}

func TestPoll_Timeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	result, err := lima.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return false, stateStillWaiting, nil
	}, lima.WithTimeout(50*time.Millisecond))
	if err == nil {
		t.Fatal("Poll() expected timeout error, got nil")
	}

	if _, ok := errors.AsType[*lima.PollError](err); !ok {
		t.Errorf("Poll() error = %T, want *lima.PollError", err)
	}

	if result != stateStillWaiting {
		t.Errorf("Poll() result = %q, want %q", result, stateStillWaiting)
	}

	if callCount < 2 {
		t.Errorf("Poll() check called %d times, want at least 2", callCount)
	}
}

func TestPoll_DelayCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	ctx, cancel := context.WithCancel(t.Context())

	// Use a short initial delay so the test runs fast.
	_, err := lima.Poll(ctx, func(_ context.Context) (bool, string, error) {
		callCount++

		// First call: do nothing, let delay start.
		// Second call: cancel context during the delay window.
		if callCount >= 2 {
			cancel()
		}

		return false, stateStillWaiting, nil
	}, lima.WithInitialDelay(100*time.Millisecond), lima.WithTimeout(10*time.Second))
	if err == nil {
		t.Fatal("Poll() expected error for cancelled context during delay, got nil")
	}

	if !strings.Contains(err.Error(), "poll cancelled") {
		t.Errorf("Poll() error = %v, want to contain %q", err, "poll cancelled")
	}
}

func TestPoll_RetriesExhausted(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	// Use a long timeout so retries exhaust before timeout.
	_, err := lima.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return false, stateStillWaiting, nil
	}, lima.WithRetries(3), lima.WithTimeout(30*time.Second), lima.WithInitialDelay(100*time.Millisecond))
	if err == nil {
		t.Fatal("Poll() expected error for exhausted retries, got nil")
	}

	if _, ok := errors.AsType[*lima.PollError](err); !ok {
		t.Errorf("Poll() error = %T, want *lima.PollError", err)
	}

	if callCount != 3 {
		t.Errorf("Poll() check called %d times, want 3", callCount)
	}
}

// ── PollLoop ────────────────────────────────────────────────────────────────

func TestPollLoop_InvalidRetries(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	_, err := lima.PollLoop(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return true, "", nil
	}, lima.PollConfig{
		Timeout:      lima.DefaultPollTimeout,
		MaxRetries:   0,
		InitialDelay: lima.DefaultInitialDelay,
		MaxDelay:     lima.DefaultMaxDelay,
	})
	if !errors.Is(err, lima.ErrInvalidRetries) {
		t.Fatalf("PollLoop(0) error = %v, want ErrInvalidRetries", err)
	}

	if callCount != 0 {
		t.Errorf("PollLoop(0) check called %d times, want 0", callCount)
	}
}

func TestPollLoop_Success(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	cfg := lima.DefaultPollConfig([]lima.PollOption{
		lima.WithRetries(5),
	})

	result, err := lima.PollLoop(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return true, "done", nil
	}, cfg)
	if err != nil {
		t.Fatalf("PollLoop() error = %v", err)
	}

	if result != "done" {
		t.Errorf("PollLoop() result = %q, want %q", result, "done")
	}

	if callCount != 1 {
		t.Errorf("PollLoop() check called %d times, want 1", callCount)
	}
}

func TestPollLoop_Timeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	cfg := lima.DefaultPollConfig([]lima.PollOption{
		lima.WithRetries(10),
		lima.WithTimeout(50 * time.Millisecond),
		lima.WithInitialDelay(5 * time.Millisecond),
	})

	_, err := lima.PollLoop(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return false, stateStillWaiting, nil
	}, cfg)
	if err == nil {
		t.Fatal("PollLoop() expected timeout error, got nil")
	}

	if _, ok := errors.AsType[*lima.PollError](err); !ok {
		t.Errorf("PollLoop() error = %T, want *lima.PollError", err)
	}

	if callCount < 3 {
		t.Errorf("PollLoop() check called %d times, want at least 3", callCount)
	}
}

func TestPollLoop_ContextCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	ctx, cancel := context.WithCancel(t.Context())

	_, err := lima.PollLoop(ctx, func(_ context.Context) (bool, string, error) {
		callCount++

		if callCount >= 2 {
			cancel()
		}

		return false, stateStillWaiting, nil
	}, lima.DefaultPollConfig([]lima.PollOption{
		lima.WithRetries(10),
		lima.WithTimeout(10 * time.Second),
	}))
	if err == nil {
		t.Fatal("PollLoop() expected context cancelled error, got nil")
	}

	if !strings.Contains(err.Error(), "poll cancelled") {
		t.Errorf("PollLoop() error = %v, want to contain %q", err, "poll cancelled")
	}

	if callCount != 2 {
		t.Errorf("PollLoop() check called %d times, want 2", callCount)
	}
}

func TestPollLoop_ContextAlreadyCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := lima.PollLoop(ctx, func(_ context.Context) (bool, string, error) {
		t.Error("PollLoop() check should not be called when context is already cancelled")

		return false, "", nil
	}, lima.DefaultPollConfig([]lima.PollOption{
		lima.WithRetries(5),
		lima.WithTimeout(10 * time.Second),
	}))
	if err == nil {
		t.Fatal("PollLoop() expected context cancelled error, got nil")
	}

	if !strings.Contains(err.Error(), "poll cancelled") {
		t.Errorf("PollLoop() error = %v, want to contain %q", err, "poll cancelled")
	}
}

func TestPollLoop_RetriesExhausted(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	// Short initial delay + long timeout + small MaxRetries ensures
	// retries exhaust before the timeout fires.
	cfg := lima.DefaultPollConfig([]lima.PollOption{
		lima.WithRetries(3),
		lima.WithTimeout(30 * time.Second),
		lima.WithInitialDelay(100 * time.Millisecond),
	})

	_, err := lima.PollLoop(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return false, stateStillWaiting, nil
	}, cfg)
	if err == nil {
		t.Fatal("PollLoop() expected timeout error for exhausted retries, got nil")
	}

	if _, ok := errors.AsType[*lima.PollError](err); !ok {
		t.Errorf("PollLoop() error = %T, want *lima.PollError", err)
	}

	if callCount != 3 {
		t.Errorf("PollLoop() check called %d times, want 3", callCount)
	}
}

// ── ExponentialDelay ───────────────────────────────────────────────────────

func TestExponentialDelay(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name     string
		delay    time.Duration
		initial  time.Duration
		ceiling  time.Duration
		expected time.Duration
	}{
		{
			name:     "zero uses initial",
			delay:    0,
			initial:  time.Second,
			ceiling:  5 * time.Second,
			expected: time.Second,
		},
		{
			name:     "double",
			delay:    time.Second,
			initial:  time.Second,
			ceiling:  5 * time.Second,
			expected: 2 * time.Second,
		},
		{
			name:     "double then cap",
			delay:    3 * time.Second,
			initial:  time.Second,
			ceiling:  5 * time.Second,
			expected: 5 * time.Second,
		},
		{
			name:     "already at ceiling",
			delay:    5 * time.Second,
			initial:  time.Second,
			ceiling:  5 * time.Second,
			expected: 5 * time.Second,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.ExponentialDelay(testCase.delay, testCase.initial, testCase.ceiling)
			if got != testCase.expected {
				t.Errorf("ExponentialDelay(%v, %v, %v) = %v, want %v",
					testCase.delay, testCase.initial, testCase.ceiling, got, testCase.expected)
			}
		})
	}
}

// ── TimeoutError ───────────────────────────────────────────────────────────

func TestTimeoutError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	start := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)

	err := lima.TimeoutError(2*time.Minute, "failed", start)
	if err == nil {
		t.Fatal("TimeoutError() returned nil")
	}

	if err.Operation != "poll" {
		t.Errorf("PollError.Operation = %q, want %q", err.Operation, "poll")
	}

	if err.LastState != "failed" {
		t.Errorf("PollError.LastState = %q, want %q", err.LastState, "failed")
	}

	if err.Timeout != 2*time.Minute {
		t.Errorf("PollError.Timeout = %v, want %v", err.Timeout, 2*time.Minute)
	}

	if err.Error() == "" {
		t.Error("PollError.Error() is empty")
	}
}
