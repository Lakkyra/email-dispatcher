package dispatcher

import (
	"math/rand"
	"time"
)

const (
	MaxRetryAttempts = 3
	BaseRetryDelay   = 10 * time.Second
)

// ComputeBackoff calculates the exponential backoff duration with randomized jitter.
func ComputeBackoff(attempt int) time.Duration {
	if attempt <= 0 {
		attempt = 1
	}
	if attempt > MaxRetryAttempts {
		attempt = MaxRetryAttempts
	}

	// Exponential delay: 10s, 20s, 40s
	multiplier := 1 << (attempt - 1)
	delay := time.Duration(multiplier) * BaseRetryDelay

	// Add jitter between 0 and 2 seconds
	jitter := time.Duration(rand.Intn(2000)) * time.Millisecond
	return delay + jitter
}
