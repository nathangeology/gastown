package envelope

import "context"

// CheckResult is the outcome of a single deterministic patrol check.
type CheckResult struct {
	OK    bool   // true if the check passed with no issues
	Issue string // non-empty description when OK is false
}

// CheckKind identifies the type of patrol check.
type CheckKind string

const (
	CheckDoltHealth       CheckKind = "dolt_health"
	CheckSessionLiveness  CheckKind = "session_liveness"
	CheckConvoyStatus     CheckKind = "convoy_status"
	CheckDogCompletion    CheckKind = "dog_completion"
)

// CheckFunc is a function that performs a single deterministic patrol check.
// It returns whether the check passed and, if not, a description of the issue.
type CheckFunc func(ctx context.Context) CheckResult

// EscalationTriager decides severity and routing for issues that require
// LLM judgment. Implementations may call an LLM; the interface keeps the
// patrol runner deterministic and testable.
type EscalationTriager interface {
	// Triage classifies an issue and returns the escalation description.
	// The returned string is appended to DeaconPatrolReport.Escalations.
	Triage(ctx context.Context, issue string) (string, error)
}

// RecoveryAction is a deterministic recovery that can be executed without
// LLM involvement (Requirement 7.3).
type RecoveryAction func(ctx context.Context, issue string) string

// DeaconPatrolChecker runs the Deacon's deterministic patrol cycle.
// Each check is a configurable function so callers can inject real or
// test implementations.
type DeaconPatrolChecker struct {
	// Checks maps check kinds to their implementations. All registered
	// checks run on every patrol cycle.
	Checks map[CheckKind]CheckFunc

	// Recoveries maps check kinds to deterministic recovery actions
	// executed when a check fails and does not require LLM triage.
	Recoveries map[CheckKind]RecoveryAction

	// TriageKinds lists check kinds whose failures require LLM triage
	// rather than deterministic recovery.
	TriageKinds map[CheckKind]bool

	// Triager is the LLM-backed escalation triage interface.
	// May be nil if no LLM triage is configured.
	Triager EscalationTriager
}

// RunPatrol executes all registered checks and produces a typed
// DeaconPatrolReport (Requirement 7.1, 7.4). Deterministic checks run
// first; failures are either recovered deterministically (Requirement 7.3)
// or routed to the EscalationTriager for LLM triage (Requirement 7.2).
func (d *DeaconPatrolChecker) RunPatrol(ctx context.Context) (*DeaconPatrolReport, error) {
	report := &DeaconPatrolReport{
		ChecksPerformed: []string{},
		IssuesDetected:  []string{},
		ActionsTaken:    []string{},
		Escalations:     []string{},
	}

	for kind, check := range d.Checks {
		report.ChecksPerformed = append(report.ChecksPerformed, string(kind))

		result := check(ctx)
		if result.OK {
			continue
		}

		report.IssuesDetected = append(report.IssuesDetected, result.Issue)

		// Route to LLM triage or deterministic recovery.
		if d.TriageKinds[kind] && d.Triager != nil {
			escalation, err := d.Triager.Triage(ctx, result.Issue)
			if err != nil {
				// Triage failure is itself an issue; record it.
				report.IssuesDetected = append(report.IssuesDetected,
					"triage error for "+string(kind)+": "+err.Error())
				continue
			}
			report.Escalations = append(report.Escalations, escalation)
		} else if recovery, ok := d.Recoveries[kind]; ok {
			action := recovery(ctx, result.Issue)
			report.ActionsTaken = append(report.ActionsTaken, action)
		}
	}

	return report, nil
}
