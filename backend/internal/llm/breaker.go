package llm

import (
	"sync"
	"time"
)

// BreakerState represents the 3-state circuit breaker lifecycle.
type BreakerState string

const (
	StateClosed   BreakerState = "CLOSED"
	StateOpen     BreakerState = "OPEN"
	StateHalfOpen BreakerState = "HALF_OPEN"
)

const (
	DefaultConsecutiveFailures = 5
	DefaultErrorWindow         = 30 * time.Second
	DefaultOpenCooldown        = 30 * time.Second
	DefaultHalfOpenSuccesses   = 2
	DefaultMinWindowRequests   = 5
)

type callOutcome struct {
	ts      time.Time
	success bool
}

// CircuitBreaker guards upstream LLM providers against cascading failures:
//
//	CLOSED --(5 consecutive err OR >50% err in 30s, min 5 calls)--> OPEN
//	  ^                                                              |
//	  |                                                        (30s cooldown)
//	  |                                                              v
//	  +--------------(2 consecutive successes)------------------ HALF_OPEN
//	                                                                 |
//	                                                           (probe failure)
//	                                                                 v
//	                                                               OPEN
type CircuitBreaker struct {
	mu sync.Mutex

	state               BreakerState
	consecutiveFailures int
	halfOpenSuccesses   int
	openedAt            time.Time
	outcomes            []callOutcome

	consecutiveLimit  int
	window            time.Duration
	cooldown          time.Duration
	halfOpenRequired  int
	minWindowRequests int
	nowFn             func() time.Time
}

// NewCircuitBreaker constructs a circuit breaker with production defaults.
func NewCircuitBreaker(nowFn func() time.Time) *CircuitBreaker {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &CircuitBreaker{
		state:             StateClosed,
		consecutiveLimit:  DefaultConsecutiveFailures,
		window:            DefaultErrorWindow,
		cooldown:          DefaultOpenCooldown,
		halfOpenRequired:  DefaultHalfOpenSuccesses,
		minWindowRequests: DefaultMinWindowRequests,
		nowFn:             nowFn,
	}
}

// Allow reports whether a live request may proceed. Transitions OPEN -> HALF_OPEN
// automatically once cooldown elapses.
func (b *CircuitBreaker) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.nowFn()
	if b.state == StateOpen {
		if now.Sub(b.openedAt) >= b.cooldown {
			b.state = StateHalfOpen
			b.halfOpenSuccesses = 0
			return true
		}
		return false
	}
	return true
}

// RecordSuccess updates state on a successful upstream call.
func (b *CircuitBreaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.nowFn()
	b.prune(now)

	switch b.state {
	case StateHalfOpen:
		b.halfOpenSuccesses++
		if b.halfOpenSuccesses >= b.halfOpenRequired {
			b.state = StateClosed
			b.consecutiveFailures = 0
			b.halfOpenSuccesses = 0
			b.outcomes = nil
		}
	case StateClosed:
		b.consecutiveFailures = 0
		b.outcomes = append(b.outcomes, callOutcome{ts: now, success: true})
	}
}

// RecordFailure updates state on a failed upstream call.
func (b *CircuitBreaker) RecordFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.nowFn()
	b.prune(now)

	switch b.state {
	case StateHalfOpen:
		b.state = StateOpen
		b.openedAt = now
		b.halfOpenSuccesses = 0
	case StateClosed:
		b.consecutiveFailures++
		b.outcomes = append(b.outcomes, callOutcome{ts: now, success: false})
		if b.consecutiveFailures >= b.consecutiveLimit || b.windowErrorRateExceeded() {
			b.state = StateOpen
			b.openedAt = now
			b.halfOpenSuccesses = 0
		}
	}
}

// State returns the current breaker state.
func (b *CircuitBreaker) State() BreakerState {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == StateOpen && b.nowFn().Sub(b.openedAt) >= b.cooldown {
		return StateHalfOpen
	}
	return b.state
}

func (b *CircuitBreaker) prune(now time.Time) {
	cutoff := now.Add(-b.window)
	idx := 0
	for idx < len(b.outcomes) && b.outcomes[idx].ts.Before(cutoff) {
		idx++
	}
	if idx > 0 {
		b.outcomes = append([]callOutcome(nil), b.outcomes[idx:]...)
	}
}

func (b *CircuitBreaker) windowErrorRateExceeded() bool {
	if len(b.outcomes) < b.minWindowRequests {
		return false
	}
	failures := 0
	for _, o := range b.outcomes {
		if !o.success {
			failures++
		}
	}
	return float64(failures)/float64(len(b.outcomes)) > 0.5
}
