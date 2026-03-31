package envelope

import (
	"fmt"
	"time"
)

// State represents the envelope state machine states.
type State string

const (
	StateInitializing     State = "INITIALIZING"
	StateValidatingInput  State = "VALIDATING_INPUT"
	StateDispatched       State = "DISPATCHED"
	StateRunning          State = "RUNNING"
	StateValidatingOutput State = "VALIDATING_OUTPUT"
	StateCompleted        State = "COMPLETED"
	StateFailed           State = "FAILED"
	StateTimedOut         State = "TIMED_OUT"
	StateRetrying         State = "RETRYING"
	StateEscalated        State = "ESCALATED"
)

// validTransitions defines the allowed (from, to) state pairs.
var validTransitions = map[State][]State{
	StateInitializing:     {StateValidatingInput},
	StateValidatingInput:  {StateDispatched, StateFailed},
	StateDispatched:       {StateRunning},
	StateRunning:          {StateValidatingOutput, StateTimedOut},
	StateValidatingOutput: {StateCompleted, StateFailed},
	StateTimedOut:         {StateRetrying, StateEscalated},
	StateRetrying:         {StateDispatched},
}

// Transition records a state change with metadata.
type Transition struct {
	EnvelopeID string    `json:"envelope_id"`
	Role       string    `json:"role"`
	From       State     `json:"from"`
	To         State     `json:"to"`
	Timestamp  time.Time `json:"timestamp"`
	Error      string    `json:"error,omitempty"`
}

// Budget defines resource limits for an envelope invocation.
type Budget struct {
	MaxTokens   int           `json:"max_tokens"`
	MaxWallTime time.Duration `json:"max_wall_time"`
}

// RetryPolicy defines retry behavior on failure/timeout.
type RetryPolicy struct {
	MaxRetries int           `json:"max_retries"`
	Backoff    time.Duration `json:"backoff"`
}

// EnvelopeDef defines the envelope configuration for a role.
type EnvelopeDef struct {
	Role        string      `json:"role"`
	Budget      Budget      `json:"budget"`
	RetryPolicy RetryPolicy `json:"retry_policy"`
}

// Envelope is the runtime state machine instance.
type Envelope struct {
	ID           string       `json:"id"`
	Role         string       `json:"role"`
	State        State        `json:"state"`
	Budget       Budget       `json:"budget"`
	RetryPolicy  RetryPolicy  `json:"retry_policy"`
	TokensUsed   int          `json:"tokens_used"`
	RetryCount   int          `json:"retry_count"`
	DispatchedAt time.Time    `json:"dispatched_at,omitempty"`
	Transitions  []Transition `json:"transitions"`
	LastError    string       `json:"last_error,omitempty"`
}

// isValidTransition checks whether transitioning from one state to another is allowed.
func isValidTransition(from, to State) bool {
	targets, ok := validTransitions[from]
	if !ok {
		return false
	}
	for _, t := range targets {
		if t == to {
			return true
		}
	}
	return false
}

// Transition moves the envelope to a new state, recording the event.
// Returns error if the transition is invalid from the current state.
//
// Retry policy enforcement (Requirements 2.5, 2.6):
//   - TIMED_OUT → RETRYING: allowed only when RetryCount < RetryPolicy.MaxRetries;
//     increments RetryCount on success.
//   - TIMED_OUT → ESCALATED: allowed only when RetryCount >= RetryPolicy.MaxRetries.
func (e *Envelope) Transition(to State) error {
	if !isValidTransition(e.State, to) {
		return fmt.Errorf("invalid transition from %s to %s", e.State, to)
	}

	// Enforce retry policy when leaving TIMED_OUT.
	if e.State == StateTimedOut {
		if to == StateRetrying {
			if e.RetryCount >= e.RetryPolicy.MaxRetries {
				return fmt.Errorf("invalid transition from %s to %s: retries exhausted (%d/%d)",
					e.State, to, e.RetryCount, e.RetryPolicy.MaxRetries)
			}
		}
		if to == StateEscalated {
			if e.RetryCount < e.RetryPolicy.MaxRetries {
				return fmt.Errorf("invalid transition from %s to %s: retries remaining (%d/%d)",
					e.State, to, e.RetryCount, e.RetryPolicy.MaxRetries)
			}
		}
	}

	from := e.State
	e.State = to

	// Track when we enter DISPATCHED for wall-time timeout measurement.
	if to == StateDispatched {
		e.DispatchedAt = time.Now()
	}

	// Increment retry counter when entering RETRYING.
	if to == StateRetrying {
		e.RetryCount++
	}

	t := Transition{
		EnvelopeID: e.ID,
		Role:       e.Role,
		From:       from,
		To:         to,
		Timestamp:  time.Now(),
	}
	e.Transitions = append(e.Transitions, t)

	return nil
}

// New creates a new Envelope from an EnvelopeDef, starting in INITIALIZING state.
// The id parameter should be a unique identifier for this envelope instance
// (e.g., "env-<bead-id>").
func New(def *EnvelopeDef, id string) *Envelope {
	return &Envelope{
		ID:          id,
		Role:        def.Role,
		State:       StateInitializing,
		Budget:      def.Budget,
		RetryPolicy: def.RetryPolicy,
	}
}

// CheckBudget returns true if the envelope has exceeded its token budget.
func (e *Envelope) CheckBudget() bool {
	return e.TokensUsed > e.Budget.MaxTokens
}

// RecordTokens adds token usage and checks the budget limit.
// Returns true if the budget is now exceeded.
func (e *Envelope) RecordTokens(count int) (exceeded bool) {
	e.TokensUsed += count
	return e.CheckBudget()
}

// CheckTimeout returns true if wall time has been exceeded.
// Wall time is measured from the most recent DISPATCHED transition.
func (e *Envelope) CheckTimeout() bool {
	if e.DispatchedAt.IsZero() {
		return false
	}
	return time.Since(e.DispatchedAt) > e.Budget.MaxWallTime
}
