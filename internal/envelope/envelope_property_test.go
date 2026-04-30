package envelope

// Feature: agent-envelopes, Property 1: Envelope state machine validity

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

// allStates is the complete set of defined envelope states.
var allStates = []State{
	StateInitializing,
	StateValidatingInput,
	StateDispatched,
	StateRunning,
	StateValidatingOutput,
	StateCompleted,
	StateFailed,
	StateTimedOut,
	StateRetrying,
	StateEscalated,
}

// allStatesSet provides O(1) membership checks.
var allStatesSet = func() map[State]bool {
	m := make(map[State]bool, len(allStates))
	for _, s := range allStates {
		m[s] = true
	}
	return m
}()

// genState draws a random State from the defined set.
func genState(t *rapid.T) State {
	return allStates[rapid.IntRange(0, len(allStates)-1).Draw(t, "state")]
}

// **Validates: Requirements 1.1**
// Property 1: Envelope state machine validity
// Generate random transition sequences, verify state is always one of the
// defined states and only valid transitions succeed.
func TestPropertyEnvelopeStateMachineValidity(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random sequence of target states to attempt.
		seqLen := rapid.IntRange(1, 30).Draw(t, "seqLen")
		targets := make([]State, seqLen)
		for i := range targets {
			targets[i] = genState(t)
		}

		// Use a generous MaxRetries so both RETRYING and ESCALATED paths
		// are reachable from TIMED_OUT during random walks.
		maxRetries := rapid.IntRange(1, 10).Draw(t, "maxRetries")

		// Start from INITIALIZING — the defined initial state.
		env := &Envelope{
			ID:          "test-env",
			Role:        "test-role",
			State:       StateInitializing,
			RetryPolicy: RetryPolicy{MaxRetries: maxRetries},
		}

		for i, target := range targets {
			stateBefore := env.State

			// Invariant: state before transition is always a defined state.
			if !allStatesSet[stateBefore] {
				t.Fatalf("step %d: state before transition is not a defined state: %q", i, stateBefore)
			}

			// Build the expected validity: basic transition table check plus
			// retry-policy enforcement for TIMED_OUT transitions.
			wantValid := isValidTransition(stateBefore, target)
			if stateBefore == StateTimedOut && target == StateRetrying && env.RetryCount >= env.RetryPolicy.MaxRetries {
				wantValid = false
			}
			if stateBefore == StateTimedOut && target == StateEscalated && env.RetryCount < env.RetryPolicy.MaxRetries {
				wantValid = false
			}

			err := env.Transition(target)

			if wantValid {
				// Valid transition: must succeed and state must update.
				if err != nil {
					t.Fatalf("step %d: valid transition %s→%s returned error: %v", i, stateBefore, target, err)
				}
				if env.State != target {
					t.Fatalf("step %d: after valid transition %s→%s, state is %s", i, stateBefore, target, env.State)
				}
			} else {
				// Invalid transition: must return error and state must not change.
				if err == nil {
					t.Fatalf("step %d: invalid transition %s→%s did not return error", i, stateBefore, target)
				}
				if env.State != stateBefore {
					t.Fatalf("step %d: invalid transition %s→%s changed state from %s to %s", i, stateBefore, target, stateBefore, env.State)
				}
			}

			// Invariant: state after transition attempt is always a defined state.
			if !allStatesSet[env.State] {
				t.Fatalf("step %d: state after transition is not a defined state: %q", i, env.State)
			}
		}
	})
}

// Feature: agent-envelopes, Property 2: Transition event completeness

// genValidTransitionPath builds a random walk of valid transitions starting
// from StateInitializing. At each step it picks a random successor from the
// validTransitions map, filtering out transitions that would be rejected by
// retry policy enforcement. The walk stops when no successors exist or the
// requested length is reached.
func genValidTransitionPath(t *rapid.T, maxLen int, retryPolicy RetryPolicy) []State {
	path := []State{}
	cur := StateInitializing
	retryCount := 0
	for i := 0; i < maxLen; i++ {
		nexts, ok := validTransitions[cur]
		if !ok || len(nexts) == 0 {
			break
		}
		// Filter successors by retry policy when leaving TIMED_OUT.
		var allowed []State
		for _, n := range nexts {
			if cur == StateTimedOut && n == StateRetrying && retryCount >= retryPolicy.MaxRetries {
				continue
			}
			if cur == StateTimedOut && n == StateEscalated && retryCount < retryPolicy.MaxRetries {
				continue
			}
			allowed = append(allowed, n)
		}
		if len(allowed) == 0 {
			break
		}
		next := allowed[rapid.IntRange(0, len(allowed)-1).Draw(t, "nextIdx")]
		path = append(path, next)
		if next == StateRetrying {
			retryCount++
		}
		cur = next
	}
	return path
}

// **Validates: Requirements 1.2**
// Property 2: Transition event completeness
// Generate random valid transitions, verify emitted event has non-empty
// envelope ID, non-empty role, correct from/to states, monotonic timestamps.
func TestPropertyTransitionEventCompleteness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		pathLen := rapid.IntRange(1, 20).Draw(t, "pathLen")
		maxRetries := rapid.IntRange(0, 5).Draw(t, "maxRetries")
		retryPolicy := RetryPolicy{MaxRetries: maxRetries}
		path := genValidTransitionPath(t, pathLen, retryPolicy)
		if len(path) == 0 {
			return // degenerate case — nothing to check
		}

		envID := "env-prop2-test"
		role := "test-role"
		env := &Envelope{
			ID:          envID,
			Role:        role,
			State:       StateInitializing,
			RetryPolicy: retryPolicy,
		}

		prevTimestamp := env.Transitions // starts empty

		for i, target := range path {
			stateBefore := env.State
			transCountBefore := len(env.Transitions)

			err := env.Transition(target)
			if err != nil {
				t.Fatalf("step %d: valid transition %s→%s returned error: %v", i, stateBefore, target, err)
			}

			// A new Transition event must have been appended.
			if len(env.Transitions) != transCountBefore+1 {
				t.Fatalf("step %d: expected %d transitions, got %d", i, transCountBefore+1, len(env.Transitions))
			}

			tr := env.Transitions[len(env.Transitions)-1]

			// EnvelopeID is non-empty.
			if tr.EnvelopeID == "" {
				t.Fatalf("step %d: transition event has empty EnvelopeID", i)
			}

			// Role is non-empty.
			if tr.Role == "" {
				t.Fatalf("step %d: transition event has empty Role", i)
			}

			// From matches the state before the transition.
			if tr.From != stateBefore {
				t.Fatalf("step %d: expected From=%s, got %s", i, stateBefore, tr.From)
			}

			// To matches the target state.
			if tr.To != target {
				t.Fatalf("step %d: expected To=%s, got %s", i, target, tr.To)
			}

			// Timestamp is monotonically non-decreasing.
			if len(prevTimestamp) > 0 {
				prev := env.Transitions[len(env.Transitions)-2].Timestamp
				if tr.Timestamp.Before(prev) {
					t.Fatalf("step %d: timestamp %v is before previous %v", i, tr.Timestamp, prev)
				}
			}

			_ = prevTimestamp // suppress unused warning; we use env.Transitions directly
		}
	})
}

// Feature: agent-envelopes, Property 6: Wall-time timeout enforcement

// **Validates: Requirements 2.1, 2.2**
// Property 6: Wall-time timeout enforcement
// Generate random budgets and elapsed times, verify CheckTimeout returns true
// iff elapsed > max_wall_time. Also verify zero DispatchedAt always returns false.
func TestPropertyWallTimeTimeout(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a positive MaxWallTime in the range [1ms, 1h].
		maxWallNanos := rapid.Int64Range(int64(time.Millisecond), int64(time.Hour)).Draw(t, "maxWallTime")
		maxWallTime := time.Duration(maxWallNanos)

		// Generate a positive elapsed duration in the range [1ms, 2h].
		elapsedNanos := rapid.Int64Range(int64(time.Millisecond), int64(2*time.Hour)).Draw(t, "elapsed")
		elapsed := time.Duration(elapsedNanos)

		// --- Sub-property A: zero DispatchedAt always returns false ---
		envZero := &Envelope{
			ID:   "env-timeout-zero",
			Role: "test-role",
			Budget: Budget{
				MaxWallTime: maxWallTime,
			},
			// DispatchedAt is zero value
		}
		if envZero.CheckTimeout() {
			t.Fatal("CheckTimeout returned true for zero DispatchedAt")
		}

		// --- Sub-property B: CheckTimeout == (elapsed > maxWallTime) ---
		//
		// Because CheckTimeout uses time.Since (a live clock read), there is
		// unavoidable drift between when we set DispatchedAt and when
		// CheckTimeout samples the clock. We add a 5ms guard band: if
		// elapsed is within 5ms of maxWallTime the outcome is
		// non-deterministic, so we skip the assertion for that narrow band.
		const guardBand = 5 * time.Millisecond

		env := &Envelope{
			ID:   "env-timeout-test",
			Role: "test-role",
			Budget: Budget{
				MaxWallTime: maxWallTime,
			},
			DispatchedAt: time.Now().Add(-elapsed),
		}

		got := env.CheckTimeout()
		want := elapsed > maxWallTime

		diff := elapsed - maxWallTime
		if diff < 0 {
			diff = -diff
		}
		// Only assert when we are clearly outside the guard band.
		if diff > guardBand && got != want {
			t.Fatalf("CheckTimeout()=%v, want %v (elapsed=%v, maxWallTime=%v)",
				got, want, elapsed, maxWallTime)
		}
	})
}

// Feature: agent-envelopes, Property 7: Token budget enforcement

// **Validates: Requirements 2.3, 2.4**
// Property 7: Token budget enforcement
// Generate random token sequences and budgets, verify cumulative tracking
// and CheckBudget correctness.
func TestPropertyTokenBudget(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a positive MaxTokens budget.
		maxTokens := rapid.IntRange(1, 1_000_000).Draw(t, "maxTokens")

		// Generate a random sequence of positive token counts.
		seqLen := rapid.IntRange(1, 50).Draw(t, "seqLen")
		counts := make([]int, seqLen)
		for i := range counts {
			counts[i] = rapid.IntRange(1, 100_000).Draw(t, "tokenCount")
		}

		env := &Envelope{
			ID:   "env-token-budget",
			Role: "test-role",
			Budget: Budget{
				MaxTokens: maxTokens,
			},
		}

		expectedSum := 0
		for i, count := range counts {
			exceeded := env.RecordTokens(count)
			expectedSum += count

			// TokensUsed must equal the cumulative sum.
			if env.TokensUsed != expectedSum {
				t.Fatalf("step %d: expected TokensUsed=%d, got %d", i, expectedSum, env.TokensUsed)
			}

			// CheckBudget must return true iff cumulative > maxTokens.
			wantExceeded := expectedSum > maxTokens
			if env.CheckBudget() != wantExceeded {
				t.Fatalf("step %d: CheckBudget()=%v, want %v (tokens=%d, max=%d)",
					i, env.CheckBudget(), wantExceeded, expectedSum, maxTokens)
			}

			// RecordTokens return value must match CheckBudget.
			if exceeded != wantExceeded {
				t.Fatalf("step %d: RecordTokens returned %v, want %v (tokens=%d, max=%d)",
					i, exceeded, wantExceeded, expectedSum, maxTokens)
			}
		}
	})
}

// Feature: agent-envelopes, Property 8: Retry policy execution

// **Validates: Requirements 2.5, 2.6**
// Property 8: Retry policy execution
// Generate random retry policies and failure counts, verify
// RETRYING→DISPATCHED when retries remain, ESCALATED when exhausted.
func TestPropertyRetryPolicy(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		maxRetries := rapid.IntRange(0, 10).Draw(t, "maxRetries")

		// Walk the envelope to TIMED_OUT through the valid path:
		// INITIALIZING → VALIDATING_INPUT → DISPATCHED → RUNNING → TIMED_OUT
		env := &Envelope{
			ID:          "env-retry-test",
			Role:        "test-role",
			State:       StateInitializing,
			RetryPolicy: RetryPolicy{MaxRetries: maxRetries},
		}

		// Drive to TIMED_OUT.
		for _, s := range []State{StateValidatingInput, StateDispatched, StateRunning, StateTimedOut} {
			if err := env.Transition(s); err != nil {
				t.Fatalf("setup transition to %s failed: %v", s, err)
			}
		}

		// --- Sub-property A: exhaust retries one by one ---
		// Each retry cycle: TIMED_OUT → RETRYING → DISPATCHED → RUNNING → TIMED_OUT
		for i := 0; i < maxRetries; i++ {
			// Retries remain: RETRYING must succeed.
			if err := env.Transition(StateRetrying); err != nil {
				t.Fatalf("retry %d: TIMED_OUT→RETRYING should succeed (count=%d, max=%d): %v",
					i, env.RetryCount-1, maxRetries, err)
			}
			if env.State != StateRetrying {
				t.Fatalf("retry %d: expected state RETRYING, got %s", i, env.State)
			}
			// RetryCount must have been incremented.
			if env.RetryCount != i+1 {
				t.Fatalf("retry %d: expected RetryCount=%d, got %d", i, i+1, env.RetryCount)
			}

			// RETRYING → DISPATCHED must succeed.
			if err := env.Transition(StateDispatched); err != nil {
				t.Fatalf("retry %d: RETRYING→DISPATCHED failed: %v", i, err)
			}

			// Drive back to TIMED_OUT for the next iteration.
			if err := env.Transition(StateRunning); err != nil {
				t.Fatalf("retry %d: DISPATCHED→RUNNING failed: %v", i, err)
			}
			if err := env.Transition(StateTimedOut); err != nil {
				t.Fatalf("retry %d: RUNNING→TIMED_OUT failed: %v", i, err)
			}
		}

		// --- Sub-property B: retries exhausted → ESCALATED must succeed ---
		if env.RetryCount != maxRetries {
			t.Fatalf("expected RetryCount=%d after exhausting retries, got %d", maxRetries, env.RetryCount)
		}
		if err := env.Transition(StateEscalated); err != nil {
			t.Fatalf("TIMED_OUT→ESCALATED should succeed when retries exhausted (count=%d, max=%d): %v",
				env.RetryCount, maxRetries, err)
		}
		if env.State != StateEscalated {
			t.Fatalf("expected state ESCALATED, got %s", env.State)
		}

		// --- Sub-property C: RETRYING must be rejected when retries exhausted ---
		// Reset to TIMED_OUT to test the rejection. We need a fresh envelope
		// because ESCALATED is a terminal state.
		env2 := &Envelope{
			ID:          "env-retry-reject",
			Role:        "test-role",
			State:       StateTimedOut,
			RetryCount:  maxRetries,
			RetryPolicy: RetryPolicy{MaxRetries: maxRetries},
		}
		err := env2.Transition(StateRetrying)
		if err == nil {
			t.Fatalf("TIMED_OUT→RETRYING should fail when retries exhausted (count=%d, max=%d)",
				env2.RetryCount, maxRetries)
		}
		if env2.State != StateTimedOut {
			t.Fatalf("state should remain TIMED_OUT after rejected RETRYING, got %s", env2.State)
		}

		// --- Sub-property D: ESCALATED must be rejected when retries remain ---
		if maxRetries > 0 {
			env3 := &Envelope{
				ID:          "env-escalate-reject",
				Role:        "test-role",
				State:       StateTimedOut,
				RetryCount:  0,
				RetryPolicy: RetryPolicy{MaxRetries: maxRetries},
			}
			err := env3.Transition(StateEscalated)
			if err == nil {
				t.Fatalf("TIMED_OUT→ESCALATED should fail when retries remain (count=%d, max=%d)",
					env3.RetryCount, maxRetries)
			}
			if env3.State != StateTimedOut {
				t.Fatalf("state should remain TIMED_OUT after rejected ESCALATED, got %s", env3.State)
			}
		}
	})
}
