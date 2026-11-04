package lima

import (
	"context"
	"fmt"
	"time"
)

// PollError is returned when a polling operation exceeds its timeout.
type PollError struct {
	Operation     string
	LastState     string
	Timeout       time.Duration
	Elapsed       time.Duration
	LastAttemptAt time.Time
}

func (e *PollError) Error() string {
	return fmt.Sprintf(
		"%s timed out after %v (last state: %q, last attempt: %s)",
		e.Operation, e.Timeout, e.LastState, e.LastAttemptAt.Format(time.TimeOnly))
}

// PollOption configures polling behavior.
// Options are pure functions that return a new PollerOptions — no mutation.
type PollOption func(PollerOptions) PollerOptions

// Poller encapsulates polling configuration and behavior.
// It follows the same pattern as Controller, ConfigRouter, and KeyedLock:
// instantiated once and injected as a dependency.
type Poller struct {
	Options PollerOptions
}

// NewPoller creates a Poller with the given configuration and optional modifiers.
func NewPoller(opts PollerOptions, fn ...PollOption) *Poller {
	for _, f := range fn {
		opts = f(opts)
	}

	return &Poller{Options: opts}
}

// Poll repeatedly calls check until it returns true or the deadline expires.
func (p *Poller) Poll(ctx context.Context, check func(ctx context.Context) (bool, string, error)) error {
	_, err := PollLoop(ctx, check, p.Options)

	return err
}

// PollerOptions holds the configuration for polling operations.
type PollerOptions struct {
	Timeout      time.Duration
	MaxRetries   int
	InitialDelay time.Duration
	MaxDelay     time.Duration
}

// WithTimeout sets the maximum polling duration.
func WithTimeout(d time.Duration) PollOption {
	return func(opts PollerOptions) PollerOptions {
		opts.Timeout = d

		return opts
	}
}

// WithRetries sets the maximum number of polling attempts.
func WithRetries(n int) PollOption {
	return func(opts PollerOptions) PollerOptions {
		opts.MaxRetries = n

		return opts
	}
}

// WithInitialDelay sets the delay between polling attempts.
func WithInitialDelay(d time.Duration) PollOption {
	return func(opts PollerOptions) PollerOptions {
		opts.InitialDelay = d

		return opts
	}
}

// Poll repeatedly calls check until it returns true or the deadline expires.
func Poll(ctx context.Context, check func(ctx context.Context) (bool, string, error),
	opts PollerOptions,
) (string, error) {
	return PollLoop(ctx, check, opts)
}

// PollLoop runs the polling loop with exponential backoff.
func PollLoop(ctx context.Context, check func(ctx context.Context) (bool, string, error),
	opts PollerOptions,
) (string, error) {
	if opts.MaxRetries <= 0 {
		return "", ErrInvalidRetries
	}

	var delay time.Duration

	start := time.Now()

	for range opts.MaxRetries {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("poll cancelled: %w", ctx.Err())
		default:
		}

		done, state, err := check(ctx)
		if err != nil {
			return state, err
		}

		if done {
			return state, nil
		}

		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return state, fmt.Errorf("poll cancelled: %w", ctx.Err())
		}

		delay = ExponentialDelay(delay, opts.InitialDelay, opts.MaxDelay)

		if time.Since(start) > opts.Timeout {
			return state, TimeoutError(opts.Timeout, state, start)
		}
	}

	return "", TimeoutError(opts.Timeout, "", start)
}

// ExponentialDelay returns the next delay with exponential backoff.
func ExponentialDelay(delay, initial, ceiling time.Duration) time.Duration {
	if delay == 0 {
		delay = initial
	} else {
		delay *= 2
	}

	if delay > ceiling {
		delay = ceiling
	}

	return delay
}

// TimeoutError creates a PollError for a timeout condition.
func TimeoutError(timeout time.Duration, state string, start time.Time) *PollError {
	return &PollError{
		Operation:     "poll",
		LastState:     state,
		Timeout:       timeout,
		Elapsed:       time.Since(start),
		LastAttemptAt: time.Now(),
	}
}
