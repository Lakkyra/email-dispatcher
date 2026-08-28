package dispatcher

import (
	"context"
	"sync"
	"time"
)

// RateLimiter enforces a maximum throughput rate using a token bucket.
type RateLimiter struct {
	tokens   chan struct{}
	ticker   *time.Ticker
	stopOnce sync.Once
	stopChan chan struct{}
}

// NewRateLimiter creates a RateLimiter that yields up to ratePerSecond tokens per second.
func NewRateLimiter(ratePerSecond int) *RateLimiter {
	if ratePerSecond <= 0 {
		ratePerSecond = 20
	}

	interval := time.Second / time.Duration(ratePerSecond)
	rl := &RateLimiter{
		tokens:   make(chan struct{}, ratePerSecond),
		ticker:   time.NewTicker(interval),
		stopChan: make(chan struct{}),
	}

	// Pre-fill bucket
	for i := 0; i < ratePerSecond; i++ {
		rl.tokens <- struct{}{}
	}

	// Refill loop
	go func() {
		for {
			select {
			case <-rl.stopChan:
				return
			case <-rl.ticker.C:
				select {
				case rl.tokens <- struct{}{}:
				default:
					// Bucket is full
				}
			}
		}
	}()

	return rl
}

// Wait blocks until a token is available or context is cancelled.
func (rl *RateLimiter) Wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-rl.tokens:
		return nil
	}
}

// Stop shuts down the rate limiter ticker.
func (rl *RateLimiter) Stop() {
	rl.stopOnce.Do(func() {
		rl.ticker.Stop()
		close(rl.stopChan)
	})
}
