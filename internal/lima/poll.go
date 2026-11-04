package lima

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Default polling constants.
const (
	DefaultPollTimeout  = 2 * time.Minute
	DefaultRetries      = 120
	DefaultInitialDelay = 1 * time.Second
	DefaultMaxDelay     = 5 * time.Second
)

// ErrInvalidRetries is returned when MaxRetries is zero or negative.
var ErrInvalidRetries = errors.New("MaxRetries must be positive")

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
type PollOption func(*PollConfig)

// PollConfig holds the configuration for polling operations.
type PollConfig struct {
	Timeout      time.Duration
	MaxRetries   int
	InitialDelay time.Duration
	MaxDelay     time.Duration
}

// WithTimeout sets the maximum polling duration.
func WithTimeout(d time.Duration) PollOption {
	return func(c *PollConfig) {
		c.Timeout = d
	}
}

// WithRetries sets the maximum number of polling attempts.
func WithRetries(n int) PollOption {
	return func(c *PollConfig) {
		c.MaxRetries = n
	}
}

// WithInitialDelay sets the delay between polling attempts.
func WithInitialDelay(d time.Duration) PollOption {
	return func(c *PollConfig) {
		c.InitialDelay = d
	}
}

// Poll repeatedly calls check until it returns true or the deadline expires.
func Poll(ctx context.Context, check func(ctx context.Context) (bool, string, error),
	opts ...PollOption,
) (string, error) {
	cfg := DefaultPollConfig(opts)

	return PollLoop(ctx, check, cfg)
}

// DefaultPollConfig applies defaults and user overrides.
func DefaultPollConfig(opts []PollOption) PollConfig {
	cfg := PollConfig{
		Timeout:      DefaultPollTimeout,
		MaxRetries:   DefaultRetries,
		InitialDelay: DefaultInitialDelay,
		MaxDelay:     DefaultMaxDelay,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	return cfg
}

// PollLoop runs the polling loop with exponential backoff.
func PollLoop(ctx context.Context, check func(ctx context.Context) (bool, string, error),
	cfg PollConfig,
) (string, error) {
	if cfg.MaxRetries <= 0 {
		return "", ErrInvalidRetries
	}

	var delay time.Duration

	start := time.Now()

	for range cfg.MaxRetries {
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

		delay = ExponentialDelay(delay, cfg.InitialDelay, cfg.MaxDelay)

		if time.Since(start) > cfg.Timeout {
			return state, TimeoutError(cfg.Timeout, state, start)
		}
	}

	return "", TimeoutError(cfg.Timeout, "", start)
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
