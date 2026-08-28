package dispatcher

import (
	"sync"
	"time"
)

type CircuitState string

const (
	StateClosed   CircuitState = "closed"    // Normal, allowing traffic
	StateOpen     CircuitState = "open"      // Tripped, blocking traffic
	StateHalfOpen CircuitState = "half-open" // Probing server recovery
)

// CircuitBreaker halts dispatches if repeated connection failures occur.
type CircuitBreaker struct {
	mu           sync.RWMutex
	state        CircuitState
	failures     int
	threshold    int
	cooldown     time.Duration
	lastStateChg time.Time
}

// NewCircuitBreaker creates a circuit breaker that trips after threshold consecutive failures.
func NewCircuitBreaker(threshold int, cooldown time.Duration) *CircuitBreaker {
	if threshold <= 0 {
		threshold = 5
	}
	if cooldown <= 0 {
		cooldown = 10 * time.Second
	}
	return &CircuitBreaker{
		state:        StateClosed,
		threshold:    threshold,
		cooldown:     cooldown,
		lastStateChg: time.Now(),
	}
}

// Allow returns true if the request is permitted to proceed.
func (cb *CircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		return true
	case StateOpen:
		if time.Since(cb.lastStateChg) > cb.cooldown {
			cb.state = StateHalfOpen
			cb.lastStateChg = time.Now()
			return true // Allow one probe request
		}
		return false
	case StateHalfOpen:
		return true
	}
	return true
}

// RecordSuccess indicates a successful operation, resetting the circuit breaker.
func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures = 0
	cb.state = StateClosed
	cb.lastStateChg = time.Now()
}

// RecordFailure notes an error and trips the breaker if threshold is reached.
func (cb *CircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures++
	if cb.failures >= cb.threshold || cb.state == StateHalfOpen {
		cb.state = StateOpen
		cb.lastStateChg = time.Now()
	}
}

// State returns the current circuit state.
func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}
