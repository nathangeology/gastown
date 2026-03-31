package metrics

import (
	"context"
	"fmt"
	"time"
)

// MetricSource provides raw data for metric computation.
// Implementations will query Dolt, tmux, OTel records, etc.
// The default (nil source) returns zero values for all metrics.
type MetricSource interface {
	// Throughput sources (Requirement 12.1).
	BeadsClosedInWindow(ctx context.Context, window time.Duration) (int, error)
	ConvoysLandedToday(ctx context.Context) (int, error)
	MeanTimeToClose(ctx context.Context) (time.Duration, error)

	// Quality sources (Requirement 12.2).
	ReviewPassRate(ctx context.Context) (float64, error)
	CycleCountDistribution(ctx context.Context) (float64, error)
	MergeConflictRate(ctx context.Context) (float64, error)

	// Cost sources (Requirement 12.3).
	TokensPerBead(ctx context.Context) (float64, error)
	DollarsPerConvoy(ctx context.Context) (float64, error)
	CostPerRolePerDay(ctx context.Context) (float64, error)

	// Health sources (Requirement 12.4).
	PolecatCompletionRate(ctx context.Context) (float64, error)
	AgentUptimePercent(ctx context.Context) (float64, error)
	DoltLatencyP50(ctx context.Context) (time.Duration, error)
	DoltLatencyP95(ctx context.Context) (time.Duration, error)
	EscalationRate(ctx context.Context) (float64, error)
	StrandedConvoyCount(ctx context.Context) (int, error)
}

// Aggregator computes metrics on each daemon heartbeat and writes
// them to the SQLite time-series store.
type Aggregator struct {
	store    *Store
	townRoot string
	source   MetricSource
}

// NewAggregator creates an Aggregator backed by the given store.
// If source is nil, a stubSource returning zero values is used.
func NewAggregator(store *Store, townRoot string, source MetricSource) *Aggregator {
	if source == nil {
		source = &stubSource{}
	}
	return &Aggregator{
		store:    store,
		townRoot: townRoot,
		source:   source,
	}
}

// Tick computes all four metric categories and writes them to the
// store. The caller should pass a context with a 10-second timeout
// (Requirement 12.6). Tick checks ctx.Err() between categories so
// that a cancelled or timed-out context stops work promptly.
func (a *Aggregator) Tick(ctx context.Context) error {
	now := time.Now()

	if err := a.computeThroughput(ctx, now); err != nil {
		return fmt.Errorf("throughput: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context after throughput: %w", err)
	}

	if err := a.computeQuality(ctx, now); err != nil {
		return fmt.Errorf("quality: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context after quality: %w", err)
	}

	if err := a.computeCost(ctx, now); err != nil {
		return fmt.Errorf("cost: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context after cost: %w", err)
	}

	if err := a.computeHealth(ctx, now); err != nil {
		return fmt.Errorf("health: %w", err)
	}

	return nil
}

// Query returns metric values for a given name and time range.
func (a *Aggregator) Query(name string, from, to time.Time) ([]MetricPoint, error) {
	return a.store.Query(name, from, to)
}

// Latest returns the most recent value for each metric.
func (a *Aggregator) Latest() (map[string]MetricPoint, error) {
	return a.store.Latest()
}

// --- category computation helpers ---

func (a *Aggregator) computeThroughput(ctx context.Context, now time.Time) error {
	labels := map[string]string{}

	// Beads closed per hour: count of beads closed in the last hour.
	closed, err := a.source.BeadsClosedInWindow(ctx, 1*time.Hour)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricBeadsClosedPerHour, err)
	}
	if err := a.store.Write(now, CategoryThroughput, MetricBeadsClosedPerHour, float64(closed), labels); err != nil {
		return err
	}

	// Convoys landed per day.
	landed, err := a.source.ConvoysLandedToday(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricConvoysLandedPerDay, err)
	}
	if err := a.store.Write(now, CategoryThroughput, MetricConvoysLandedPerDay, float64(landed), labels); err != nil {
		return err
	}

	// Mean time to close (stored as hours).
	mttc, err := a.source.MeanTimeToClose(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricMeanTimeToClose, err)
	}
	if err := a.store.Write(now, CategoryThroughput, MetricMeanTimeToClose, mttc.Hours(), labels); err != nil {
		return err
	}

	return nil
}

func (a *Aggregator) computeQuality(ctx context.Context, now time.Time) error {
	labels := map[string]string{}

	// Review pass rate (0.0–1.0).
	passRate, err := a.source.ReviewPassRate(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricReviewPassRate, err)
	}
	if err := a.store.Write(now, CategoryQuality, MetricReviewPassRate, passRate, labels); err != nil {
		return err
	}

	// Cycle count distribution (average cycles per review).
	cycleDist, err := a.source.CycleCountDistribution(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricCycleCountDistribution, err)
	}
	if err := a.store.Write(now, CategoryQuality, MetricCycleCountDistribution, cycleDist, labels); err != nil {
		return err
	}

	// Merge conflict rate (0.0–1.0).
	conflictRate, err := a.source.MergeConflictRate(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricMergeConflictRate, err)
	}
	if err := a.store.Write(now, CategoryQuality, MetricMergeConflictRate, conflictRate, labels); err != nil {
		return err
	}

	return nil
}

func (a *Aggregator) computeCost(ctx context.Context, now time.Time) error {
	labels := map[string]string{}

	// Tokens per bead.
	tpb, err := a.source.TokensPerBead(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricTokensPerBead, err)
	}
	if err := a.store.Write(now, CategoryCost, MetricTokensPerBead, tpb, labels); err != nil {
		return err
	}

	// Dollars per convoy.
	dpc, err := a.source.DollarsPerConvoy(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricDollarsPerConvoy, err)
	}
	if err := a.store.Write(now, CategoryCost, MetricDollarsPerConvoy, dpc, labels); err != nil {
		return err
	}

	// Cost per role per day.
	cprd, err := a.source.CostPerRolePerDay(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricCostPerRolePerDay, err)
	}
	if err := a.store.Write(now, CategoryCost, MetricCostPerRolePerDay, cprd, labels); err != nil {
		return err
	}

	return nil
}

func (a *Aggregator) computeHealth(ctx context.Context, now time.Time) error {
	labels := map[string]string{}

	// Polecat completion rate (0.0–1.0).
	pcr, err := a.source.PolecatCompletionRate(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricPolecatCompletionRate, err)
	}
	if err := a.store.Write(now, CategoryHealth, MetricPolecatCompletionRate, pcr, labels); err != nil {
		return err
	}

	// Agent uptime percentage (0.0–100.0).
	uptime, err := a.source.AgentUptimePercent(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricAgentUptime, err)
	}
	if err := a.store.Write(now, CategoryHealth, MetricAgentUptime, uptime, labels); err != nil {
		return err
	}

	// Dolt query latency p50 (stored as milliseconds).
	p50, err := a.source.DoltLatencyP50(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricDoltLatencyP50, err)
	}
	if err := a.store.Write(now, CategoryHealth, MetricDoltLatencyP50, float64(p50.Milliseconds()), labels); err != nil {
		return err
	}

	// Dolt query latency p95 (stored as milliseconds).
	p95, err := a.source.DoltLatencyP95(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricDoltLatencyP95, err)
	}
	if err := a.store.Write(now, CategoryHealth, MetricDoltLatencyP95, float64(p95.Milliseconds()), labels); err != nil {
		return err
	}

	// Escalation rate (0.0–1.0).
	escRate, err := a.source.EscalationRate(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricEscalationRate, err)
	}
	if err := a.store.Write(now, CategoryHealth, MetricEscalationRate, escRate, labels); err != nil {
		return err
	}

	// Stranded convoy count.
	stranded, err := a.source.StrandedConvoyCount(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", MetricStrandedConvoyCount, err)
	}
	if err := a.store.Write(now, CategoryHealth, MetricStrandedConvoyCount, float64(stranded), labels); err != nil {
		return err
	}

	return nil
}

// --- stub source (zero values) ---

// stubSource is the default MetricSource that returns zero values.
// It is used when no real data source is available yet.
type stubSource struct{}

func (s *stubSource) BeadsClosedInWindow(_ context.Context, _ time.Duration) (int, error) {
	return 0, nil // TODO: query Dolt issues + events tables
}
func (s *stubSource) ConvoysLandedToday(_ context.Context) (int, error) {
	return 0, nil // TODO: query Dolt convoy table
}
func (s *stubSource) MeanTimeToClose(_ context.Context) (time.Duration, error) {
	return 0, nil // TODO: compute from Dolt issue open/close timestamps
}
func (s *stubSource) ReviewPassRate(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from review pipeline results on beads
}
func (s *stubSource) CycleCountDistribution(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from review cycle counts on beads
}
func (s *stubSource) MergeConflictRate(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from refinery merge results
}
func (s *stubSource) TokensPerBead(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from OTel agent.usage + envelope token tracking
}
func (s *stubSource) DollarsPerConvoy(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from token costs per convoy
}
func (s *stubSource) CostPerRolePerDay(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from per-role token usage
}
func (s *stubSource) PolecatCompletionRate(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from polecat envelope completion vs total
}
func (s *stubSource) AgentUptimePercent(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from tmux session status
}
func (s *stubSource) DoltLatencyP50(_ context.Context) (time.Duration, error) {
	return 0, nil // TODO: compute from Dolt query timing samples
}
func (s *stubSource) DoltLatencyP95(_ context.Context) (time.Duration, error) {
	return 0, nil // TODO: compute from Dolt query timing samples
}
func (s *stubSource) EscalationRate(_ context.Context) (float64, error) {
	return 0, nil // TODO: compute from escalation beads
}
func (s *stubSource) StrandedConvoyCount(_ context.Context) (int, error) {
	return 0, nil // TODO: query Dolt convoy table for stranded convoys
}
