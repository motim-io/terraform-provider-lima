package domain

// MinLimactlVersion is the minimum Lima version the provider supports. It is
// the single source of truth for the version floor: internal/lima enforces it
// on every limactl invocation, and user-facing remedies render it, so raising
// the floor updates every consumer at once.
const MinLimactlVersion = "2.3.0"
