package envelope

import (
	"context"
	"time"

	"github.com/steveyegge/gastown/internal/metrics"
)

// DefaultCadence is the default Mayor tick interval (Requirement 4.1).
const DefaultCadence = 5 * time.Minute

// TickSource provides data for the Mayor tick cycle.
// Implementations query Dolt, convoy tables, escalation beads, and
// agent session state. The interface keeps MayorTick testable without
// real infrastructure.
type TickSource interface {
	// OpenConvoys returns the status of every open convoy.
	OpenConvoys(ctx context.Context) ([]ConvoyStatus, error)
	// PendingEscalations returns the count of unresolved escalations.
	PendingEscalations(ctx context.Context) (int, error)
	// AgentHealth returns a map of agent name → health status string
	// (e.g. "healthy", "stalled", "zombie").
	AgentHealth(ctx context.Context) (map[string]string, error)
}

// LLMJudge is invoked only when a Mayor tick identifies a condition
// requiring judgment: priority conflicts, reassignment, or work
// decomposition (Requirement 4.6).
type LLMJudge interface {
	// Decide takes a description of the judgment needed and returns
	// a human-readable decision string. Implementations call the LLM
	// within the Mayor envelope budget.
	Decide(ctx context.Context, prompt string) (string, error)
}

// MayorTick runs one tick of the Mayor's deterministic scheduler
// (Requirements 4.1–4.7).
type MayorTick struct {
	Cadence    time.Duration
	Aggregator *metrics.Aggregator
	Registry   *Registry
	Source     TickSource
	Judge      LLMJudge
}

// NewMayorTick creates a MayorTick with the default cadence.
// Source and Judge may be nil; nil Source skips data-dependent checks,
// nil Judge skips LLM judgment calls.
func NewMayorTick(aggregator *metrics.Aggregator, registry *Registry) *MayorTick {
	return &MayorTick{
		Cadence:    DefaultCadence,
		Aggregator: aggregator,
		Registry:   registry,
	}
}

// Run executes one Mayor tick: compute metrics, check convoys, check
// escalations, check agent health, invoke LLM only for judgment calls,
// and produce a typed TickReport (Requirements 4.2–4.7).
func (t *MayorTick) Run(ctx context.Context) (*TickReport, error) {
	start := time.Now()
	report := &TickReport{
		Timestamp: start,
		Metrics:   make(map[string]float64),
	}

	// 1. Compute metrics (deterministic) — Requirement 4.2.
	if t.Aggregator != nil {
		latest, err := t.Aggregator.Latest()
		if err != nil {
			return nil, err
		}
		for name, pt := range latest {
			report.Metrics[name] = pt.Value
		}
	}

	// Steps 2-4 require a TickSource.
	if t.Source != nil {
		// 2. Check convoy completion / stranded — Requirement 4.3.
		convoys, err := t.Source.OpenConvoys(ctx)
		if err != nil {
			return nil, err
		}
		report.ConvoyStatuses = convoys

		// 3. Check pending escalations — Requirement 4.4.
		escCount, err := t.Source.PendingEscalations(ctx)
		if err != nil {
			return nil, err
		}
		report.EscalationCount = escCount

		// 4. Check agent health — Requirement 4.5.
		health, err := t.Source.AgentHealth(ctx)
		if err != nil {
			return nil, err
		}
		report.AgentHealth = health
	}

	// 5. If judgment needed → invoke LLM — Requirement 4.6.
	if t.Judge != nil {
		decisions := t.needsJudgment(report)
		for _, prompt := range decisions {
			decision, err := t.Judge.Decide(ctx, prompt)
			if err != nil {
				// LLM errors are non-fatal; record what we can.
				report.LLMDecisions = append(report.LLMDecisions, "error: "+err.Error())
				continue
			}
			report.LLMDecisions = append(report.LLMDecisions, decision)
		}
	}

	// 6. Finalize report — Requirement 4.7.
	report.Duration = time.Since(start)
	return report, nil
}

// needsJudgment inspects the current tick state and returns prompts
// for any conditions requiring LLM judgment (priority conflicts,
// reassignment, decomposition).
func (t *MayorTick) needsJudgment(report *TickReport) []string {
	var prompts []string

	// Check for stranded convoys that may need reassignment.
	for _, cs := range report.ConvoyStatuses {
		if cs.Status == "stranded" {
			prompts = append(prompts, "Convoy "+cs.ID+" is stranded ("+cs.Progress+"). Should it be reassigned or decomposed?")
		}
	}

	// Check for stalled agents that may need triage.
	for agent, status := range report.AgentHealth {
		if status == "stalled" {
			prompts = append(prompts, "Agent "+agent+" is stalled. Should it be nudged, recycled, or escalated?")
		}
	}

	return prompts
}

// Start runs the Mayor tick on the configured cadence in a loop until
// ctx is cancelled. It is intended to be launched as a goroutine in
// the daemon.
func (t *MayorTick) Start(ctx context.Context) {
	ticker := time.NewTicker(t.Cadence)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Errors are logged but do not stop the loop.
			_, _ = t.Run(ctx)
		}
	}
}
