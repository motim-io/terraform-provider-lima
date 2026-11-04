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

const (
	testPollTimeout      = 2 * time.Minute
	testPollRetries      = 120
	testPollInitialDelay = 1 * time.Second
	testPollMaxDelay     = 5 * time.Second

	stateStillWaiting = "waiting"
	stateReady        = "ready"
)

var errCheckFailed = errors.New("check failed")

// ── PollerOptions ───────────────────────────────────────────────────────────────

func TestPollerOptions_Defaults(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cfg := lima.PollerOptions{
		Timeout:      testPollTimeout,
		MaxRetries:   testPollRetries,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
	}

	if cfg.Timeout != testPollTimeout {
		t.Errorf("PollerOptions.Timeout = %v, want %v", cfg.Timeout, testPollTimeout)
	}

	if cfg.MaxRetries != testPollRetries {
		t.Errorf("PollerOptions.MaxRetries = %d, want %d", cfg.MaxRetries, testPollRetries)
	}

	if cfg.InitialDelay != testPollInitialDelay {
		t.Errorf("PollerOptions.InitialDelay = %v, want %v", cfg.InitialDelay, testPollInitialDelay)
	}

	if cfg.MaxDelay != testPollMaxDelay {
		t.Errorf("PollerOptions.MaxDelay = %v, want %v", cfg.MaxDelay, testPollMaxDelay)
	}
}

// ── Poll ─────────────────────────────────────────────────────────────────────

func TestPoll_ImmediateSuccess(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var callCount int

	result, err := lima.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		return true, stateReady, nil
	}, lima.PollerOptions{
		Timeout:      testPollTimeout,
		MaxRetries:   testPollRetries,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
	})
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}

	if result != stateReady {
		t.Errorf("Poll() result = %q, want %q", result, stateReady)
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

		return false, stateStillWaiting, errCheckFailed
	}, lima.PollerOptions{
		Timeout:      testPollTimeout,
		MaxRetries:   testPollRetries,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
	})
	if err == nil {
		t.Fatal("Poll() expected error, got nil")
	}

	if !errors.Is(err, errCheckFailed) {
		t.Errorf("Poll() error = %v, want %v", err, errCheckFailed)
	}

	if result != stateStillWaiting {
		t.Errorf("Poll() result = %q, want %q", result, stateStillWaiting)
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
	}, lima.PollerOptions{
		Timeout:      testPollTimeout,
		MaxRetries:   testPollRetries,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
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
	}, lima.PollerOptions{
		Timeout:      50 * time.Millisecond,
		MaxRetries:   testPollRetries,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
	})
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
	}, lima.PollerOptions{
		Timeout:      10 * time.Second,
		MaxRetries:   testPollRetries,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     testPollMaxDelay,
	})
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
	}, lima.PollerOptions{
		Timeout:      30 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     testPollMaxDelay,
	})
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
	}, lima.PollerOptions{
		Timeout:      testPollTimeout,
		MaxRetries:   0,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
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

	cfg := lima.PollerOptions{
		Timeout:      testPollTimeout,
		MaxRetries:   5,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
	}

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

	cfg := lima.PollerOptions{
		Timeout:      50 * time.Millisecond,
		MaxRetries:   10,
		InitialDelay: 5 * time.Millisecond,
		MaxDelay:     testPollMaxDelay,
	}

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
	}, lima.PollerOptions{
		Timeout:      10 * time.Second,
		MaxRetries:   10,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
	})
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
	}, lima.PollerOptions{
		Timeout:      10 * time.Second,
		MaxRetries:   5,
		InitialDelay: testPollInitialDelay,
		MaxDelay:     testPollMaxDelay,
	})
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
	cfg := lima.PollerOptions{
		Timeout:      30 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     testPollMaxDelay,
	}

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

// ── ExponentialDelay ────────────────────────────────────────────────────────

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

// ── TimeoutError ────────────────────────────────────────────────────────────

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
