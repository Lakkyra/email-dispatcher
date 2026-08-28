package dispatcher

import (
	"context"
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	// Limiter with 5 tokens/second
	rl := NewRateLimiter(5)
	defer rl.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Initial tokens should be immediately available
	for i := 0; i < 5; i++ {
		if err := rl.Wait(ctx); err != nil {
			t.Fatalf("expected immediate token %d, got err: %v", i, err)
		}
	}

	// 6th token should block until ticker adds one
	start := time.Now()
	if err := rl.Wait(ctx); err != nil {
		t.Fatalf("wait failed on 6th token: %v", err)
	}
	elapsed := time.Since(start)

	if elapsed < 100*time.Millisecond {
		t.Errorf("expected throttle delay, but took only %v", elapsed)
	}
}
