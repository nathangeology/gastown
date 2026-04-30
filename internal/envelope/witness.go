package envelope

import "time"

// PolecatClassification is the health classification of a single polecat.
type PolecatClassification string

const (
	// ClassWorking means the polecat has a live session and recent activity.
	ClassWorking PolecatClassification = "working"
	// ClassIdle means the polecat has no active hook (regardless of session).
	ClassIdle PolecatClassification = "idle"
	// ClassStalled means the polecat has a live session but no activity
	// beyond the configured threshold (Requirement 5.2).
	ClassStalled PolecatClassification = "stalled"
	// ClassZombie means the polecat has no live session but still has an
	// active hook — a dead process holding a bead (Requirement 5.3).
	ClassZombie PolecatClassification = "zombie"
)

// PolecatState captures the observable state of a single polecat at the
// time of a Witness health check.
type PolecatState struct {
	SessionAlive bool      `json:"session_alive"`
	HookActive   bool      `json:"hook_active"`
	LastActivity time.Time `json:"last_activity"`
}

// DefaultStalledThreshold is the default inactivity duration after which a
// polecat with a live session is classified as stalled (Requirement 5.2).
const DefaultStalledThreshold = 5 * time.Minute

// ClassifyPolecat classifies a polecat's health based on its observable state.
// The classifications are mutually exclusive:
//
//   - Zombie:  no session + active hook  (Req 5.3)
//   - Stalled: session alive + no activity beyond threshold (Req 5.2)
//   - Working: session alive + recent activity
//   - Idle:    everything else (no session + no hook, or session + no hook)
//
// The now parameter is the current time; stalledThreshold is the inactivity
// duration that triggers the stalled classification.
func ClassifyPolecat(state PolecatState, now time.Time, stalledThreshold time.Duration) PolecatClassification {
	switch {
	case !state.SessionAlive && state.HookActive:
		// Dead session still holding a hook → zombie (Req 5.3).
		return ClassZombie

	case state.SessionAlive && state.HookActive:
		// Live session with a hook — check activity freshness.
		if now.Sub(state.LastActivity) > stalledThreshold {
			return ClassStalled // Req 5.2
		}
		return ClassWorking

	default:
		// No hook active → idle (covers both session alive and dead).
		return ClassIdle
	}
}

// BuildHealthReport produces a WitnessHealthReport from a slice of polecat
// states. Each polecat is classified exactly once, and the report counts
// satisfy the invariant: PolecatCount == WorkingCount + IdleCount +
// StalledCount + ZombieCount (Requirement 5.5).
func BuildHealthReport(states []PolecatState, now time.Time, stalledThreshold time.Duration) WitnessHealthReport {
	report := WitnessHealthReport{
		PolecatCount: len(states),
		ActionsTaken: []string{},
	}

	for _, s := range states {
		switch ClassifyPolecat(s, now, stalledThreshold) {
		case ClassWorking:
			report.WorkingCount++
		case ClassIdle:
			report.IdleCount++
		case ClassStalled:
			report.StalledCount++
		case ClassZombie:
			report.ZombieCount++
		}
	}

	return report
}
