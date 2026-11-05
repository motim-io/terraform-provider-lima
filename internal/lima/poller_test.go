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
	testPollReady   = "ready"
	testPollWaiting = "testPollWaiting"
)

// ── NewPoller ────────────────────────────────────────────────────────────────

func TestNewPoller(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	baseOpts := lima.PollerOptions{
		Timeout:      10 * time.Second,
		MaxRetries:   5,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     5 * time.Second,
	}

	poller := lima.NewPoller(baseOpts)

	if poller == nil {
		t.Fatal("lima.NewPoller() returned nil")
	}

	if poller.Options.Timeout != baseOpts.Timeout {
		t.Errorf("lima.NewPoller() Timeout = %v, want %v", poller.Options.Timeout, baseOpts.Timeout)
	}

	if poller.Options.MaxRetries != baseOpts.MaxRetries {
		t.Errorf("lima.NewPoller() MaxRetries = %d, want %d", poller.Options.MaxRetries, baseOpts.MaxRetries)
	}

	if poller.Options.InitialDelay != baseOpts.InitialDelay {
		t.Errorf("lima.NewPoller() InitialDelay = %v, want %v", poller.Options.InitialDelay, baseOpts.InitialDelay)
	}

	if poller.Options.MaxDelay != baseOpts.MaxDelay {
		t.Errorf("lima.NewPoller() MaxDelay = %v, want %v", poller.Options.MaxDelay, baseOpts.MaxDelay)
	}
}

func TestNewPoller_WithOptions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	poller := lima.NewPoller(
		lima.PollerOptions{
			Timeout:      5 * time.Second,
			MaxRetries:   3,
			InitialDelay: 100 * time.Millisecond,
			MaxDelay:     1 * time.Second,
		},
		lima.WithTimeout(10*time.Second),
		lima.WithRetries(10),
		lima.WithInitialDelay(200*time.Millisecond),
	)

	if poller.Options.Timeout != 10*time.Second {
		t.Errorf("lima.NewPoller() Timeout = %v, want %v", poller.Options.Timeout, 10*time.Second)
	}

	if poller.Options.MaxRetries != 10 {
		t.Errorf("lima.NewPoller() MaxRetries = %d, want %d", poller.Options.MaxRetries, 10)
	}

	if poller.Options.InitialDelay != 200*time.Millisecond {
		t.Errorf("lima.NewPoller() InitialDelay = %v, want %v", poller.Options.InitialDelay, 200*time.Millisecond)
	}
}

// ── Poller.Poll ──────────────────────────────────────────────────────────────

func TestPollerPoll_Success(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	callCount := 0

	err := poller.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++

		if callCount >= 2 {
			return true, testPollReady, nil
		}

		return false, testPollWaiting, nil
	})
	if err != nil {
		t.Fatalf("Poller.Poll() error = %v", err)
	}

	if callCount != 2 {
		t.Errorf("Poller.Poll() callCount = %d, want 2", callCount)
	}
}

func TestPollerPoll_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	testErr := lima.ErrInvalidRetries

	err := poller.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		return false, "", testErr
	})
	if err == nil {
		t.Fatal("Poller.Poll() expected error, got nil")
	}

	if !errors.Is(err, testErr) {
		t.Errorf("Poller.Poll() error = %v, want %v", err, testErr)
	}
}

func TestPollerPoll_Timeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      50 * time.Millisecond,
		MaxRetries:   10,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	err := poller.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		return false, "still waiting", nil
	})
	if err == nil {
		t.Fatal("Poller.Poll() expected timeout error, got nil")
	}

	pollError := &lima.PollError{
		Operation:     "poll",
		LastState:     testPollWaiting,
		Timeout:       5 * time.Second,
		Elapsed:       100 * time.Millisecond,
		LastAttemptAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	}
	if !errors.As(err, &pollError) {
		t.Errorf("Poller.Poll() error = %T, want *lima.PollError", err)
	}
}

func TestPollerPoll_ContextCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	err := poller.Poll(ctx, func(_ context.Context) (bool, string, error) {
		return false, testPollWaiting, nil
	})
	if err == nil {
		t.Fatal("Poller.Poll() expected context error, got nil")
	}
}

func TestPollLoop_ContextCancelledDuringDelay(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		time.Sleep(1 * time.Millisecond)
		cancel()
	}()

	_, err := lima.PollLoop(ctx, func(_ context.Context) (bool, string, error) {
		return false, testPollWaiting, nil
	}, lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     5 * time.Second,
	})
	if err == nil {
		t.Fatal("Poller.Poll() expected context error during delay, got nil")
	}

	if !strings.Contains(err.Error(), "poll cancelled") {
		t.Fatalf("Poller.Poll() expected context error, got: %v", err)
	}
}

func TestPollLoop_DelayFires(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	callCount := 0

	_, err := lima.PollLoop(t.Context(), func(_ context.Context) (bool, string, error) {
		callCount++
		if callCount >= 2 {
			return true, testPollReady, nil
		}

		return false, testPollWaiting, nil
	}, lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})
	if err != nil {
		t.Fatalf("PollLoop() error = %v, want nil", err)
	}
}

func TestPollLoop_InvalidRetries(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := lima.PollLoop(t.Context(), func(_ context.Context) (bool, string, error) {
		return true, testPollReady, nil
	}, lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   0,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})
	if err == nil {
		t.Fatal("PollLoop() expected error for invalid retries, got nil")
	}

	if !errors.Is(err, lima.ErrInvalidRetries) {
		t.Errorf("PollLoop() error = %v, want %v", err, lima.ErrInvalidRetries)
	}
}

// ── WithTimeout ──────────────────────────────────────────────────────────────

func TestWithTimeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := lima.PollerOptions{
		Timeout:      1 * time.Second,
		MaxRetries:   1,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	}
	result := lima.WithTimeout(10 * time.Second)(opts)

	if result.Timeout != 10*time.Second {
		t.Errorf("lima.WithTimeout() Timeout = %v, want %v", result.Timeout, 10*time.Second)
	}

	if result.MaxRetries != opts.MaxRetries {
		t.Errorf("lima.WithTimeout() MaxRetries changed = %d, want %d", result.MaxRetries, opts.MaxRetries)
	}
}

// ── WithRetries ──────────────────────────────────────────────────────────────

func TestWithRetries(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := lima.PollerOptions{
		Timeout:      1 * time.Second,
		MaxRetries:   1,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	}
	result := lima.WithRetries(5)(opts)

	if result.MaxRetries != 5 {
		t.Errorf("lima.WithRetries() MaxRetries = %d, want %d", result.MaxRetries, 5)
	}

	if result.Timeout != opts.Timeout {
		t.Errorf("lima.WithRetries() Timeout changed = %v, want %v", result.Timeout, opts.Timeout)
	}
}

// ── WithInitialDelay ─────────────────────────────────────────────────────────

func TestWithInitialDelay(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := lima.PollerOptions{
		Timeout:      1 * time.Second,
		MaxRetries:   1,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	}
	result := lima.WithInitialDelay(100 * time.Millisecond)(opts)

	if result.InitialDelay != 100*time.Millisecond {
		t.Errorf("lima.WithInitialDelay() InitialDelay = %v, want %v", result.InitialDelay, 100*time.Millisecond)
	}

	if result.Timeout != opts.Timeout {
		t.Errorf("lima.WithInitialDelay() Timeout changed = %v, want %v", result.Timeout, opts.Timeout)
	}
}

// ── PollError.Error ──────────────────────────────────────────────────────────

func TestPollErrorError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := &lima.PollError{
		Operation:     "start instance",
		LastState:     "starting",
		Timeout:       5 * time.Minute,
		Elapsed:       4999999999,
		LastAttemptAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	}

	msg := err.Error()

	if msg == "" {
		t.Error("PollError.Error() returned empty string")
	}

	if !strings.Contains(msg, "start instance") {
		t.Errorf("PollError.Error() = %q, want to contain 'start instance'", msg)
	}

	if !strings.Contains(msg, "timed out") {
		t.Errorf("PollError.Error() = %q, want to contain 'timed out'", msg)
	}
}

// ── Poll (standalone) ────────────────────────────────────────────────────────

func TestPoll(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	done := false

	result, err := lima.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		if !done {
			done = true

			return true, testPollReady, nil
		}

		return false, testPollWaiting, nil
	}, lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}

	if result != testPollReady {
		t.Errorf("Poll() result = %q, want %q", result, testPollReady)
	}
}

func TestPoll_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := lima.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		return false, "error state", lima.ErrInvalidRetries
	}, lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})
	if err == nil {
		t.Fatal("Poll() expected error, got nil")
	}
}

func TestPoll_MaxRetriesExhausted(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := lima.Poll(t.Context(), func(_ context.Context) (bool, string, error) {
		return false, testPollWaiting, nil
	}, lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   2,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})
	if err == nil {
		t.Fatal("Poll() expected timeout error, got nil")
	}

	pollError := &lima.PollError{
		Operation:     "poll",
		LastState:     testPollWaiting,
		Timeout:       5 * time.Second,
		Elapsed:       100 * time.Millisecond,
		LastAttemptAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	}
	if !errors.As(err, &pollError) {
		t.Errorf("Poll() error = %T, want *lima.PollError", err)
	}
}

// ── ExponentialDelay ─────────────────────────────────────────────────────────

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
			name:     "zero delay uses initial",
			delay:    0,
			initial:  100 * time.Millisecond,
			ceiling:  5 * time.Second,
			expected: 100 * time.Millisecond,
		},
		{
			name:     "double delay",
			delay:    100 * time.Millisecond,
			initial:  50 * time.Millisecond,
			ceiling:  5 * time.Second,
			expected: 200 * time.Millisecond,
		},
		{
			name:     "capped at ceiling",
			delay:    10 * time.Second,
			initial:  100 * time.Millisecond,
			ceiling:  1 * time.Second,
			expected: 1 * time.Second,
		},
		{
			name:     "initial equals ceiling",
			delay:    0,
			initial:  5 * time.Second,
			ceiling:  5 * time.Second,
			expected: 5 * time.Second,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.ExponentialDelay(testCase.delay, testCase.initial, testCase.ceiling)
			if got != testCase.expected {
				t.Errorf("lima.ExponentialDelay() = %v, want %v", got, testCase.expected)
			}
		})
	}
}
