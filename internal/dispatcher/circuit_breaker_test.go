package dispatcher

import (
	"testing"
	"time"
)

func TestCircuitBreaker(t *testing.T) {
	cb := NewCircuitBreaker(3, 50*time.Millisecond)

	if !cb.Allow() {
		t.Errorf("expected circuit breaker to start closed and allow traffic")
	}

	// 2 failures: still closed
	cb.RecordFailure()
	cb.RecordFailure()
	if cb.State() != StateClosed {
		t.Errorf("expected closed state after 2 failures, got %s", cb.State())
	}
	if !cb.Allow() {
		t.Errorf("expected circuit breaker to allow traffic before reaching threshold")
	}

	// 3rd failure: trips open
	cb.RecordFailure()
	if cb.State() != StateOpen {
		t.Errorf("expected open state after 3 failures, got %s", cb.State())
	}
	if cb.Allow() {
		t.Errorf("expected circuit breaker to block traffic when open")
	}

	// Wait for cooldown
	time.Sleep(60 * time.Millisecond)

	// Next allow transitions to half-open
	if !cb.Allow() {
		t.Errorf("expected half-open probe to be allowed after cooldown")
	}
	if cb.State() != StateHalfOpen {
		t.Errorf("expected half-open state, got %s", cb.State())
	}

	// Successful probe resets circuit to closed
	cb.RecordSuccess()
	if cb.State() != StateClosed {
		t.Errorf("expected closed state after success, got %s", cb.State())
	}
}
