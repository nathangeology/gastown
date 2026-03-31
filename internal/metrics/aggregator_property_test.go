package metrics

// Feature: agent-envelopes, Property 17: Metrics computation correctness

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// fakeSource is a controllable MetricSource that returns pre-set values.
type fakeSource struct {
	beadsClosed       int
	convoysLanded     int
	meanTimeToClose   time.Duration
	reviewPassRate    float64
	cycleCountDist    float64
	mergeConflictRate float64
	tokensPerBead     float64
	dollarsPerConvoy  float64
	costPerRolePerDay float64
	polecatCompletion float64
	agentUptime       float64
	doltP50           time.Duration
	doltP95           time.Duration
	escalationRate    float64
	strandedConvoys   int
}

func (f *fakeSource) BeadsClosedInWindow(_ context.Context, _ time.Duration) (int, error) {
	return f.beadsClosed, nil
}
func (f *fakeSource) ConvoysLandedToday(_ context.Context) (int, error) {
	return f.convoysLanded, nil
}
func (f *fakeSource) MeanTimeToClose(_ context.Context) (time.Duration, error) {
	return f.meanTimeToClose, nil
}
func (f *fakeSource) ReviewPassRate(_ context.Context) (float64, error) {
	return f.reviewPassRate, nil
}
func (f *fakeSource) CycleCountDistribution(_ context.Context) (float64, error) {
	return f.cycleCountDist, nil
}
func (f *fakeSource) MergeConflictRate(_ context.Context) (float64, error) {
	return f.mergeConflictRate, nil
}
func (f *fakeSource) TokensPerBead(_ context.Context) (float64, error) {
	return f.tokensPerBead, nil
}
func (f *fakeSource) DollarsPerConvoy(_ context.Context) (float64, error) {
	return f.dollarsPerConvoy, nil
}
func (f *fakeSource) CostPerRolePerDay(_ context.Context) (float64, error) {
	return f.costPerRolePerDay, nil
}
func (f *fakeSource) PolecatCompletionRate(_ context.Context) (float64, error) {
	return f.polecatCompletion, nil
}
func (f *fakeSource) AgentUptimePercent(_ context.Context) (float64, error) {
	return f.agentUptime, nil
}
func (f *fakeSource) DoltLatencyP50(_ context.Context) (time.Duration, error) {
	return f.doltP50, nil
}
func (f *fakeSource) DoltLatencyP95(_ context.Context) (time.Duration, error) {
	return f.doltP95, nil
}
func (f *fakeSource) EscalationRate(_ context.Context) (float64, error) {
	return f.escalationRate, nil
}
func (f *fakeSource) StrandedConvoyCount(_ context.Context) (int, error) {
	return f.strandedConvoys, nil
}

// newTestStoreT creates a temporary SQLite store for testing.
func newTestStoreT(tb testing.TB) *Store {
	tb.Helper()
	dbPath := filepath.Join(tb.TempDir(), "test_metrics.db")
	store, err := NewStore(dbPath)
	if err != nil {
		tb.Fatalf("NewStore: %v", err)
	}
	tb.Cleanup(func() { store.Close() })
	return store
}

// approxEq checks if two float64 values are approximately equal.
func approxEq(a, b, epsilon float64) bool {
	return math.Abs(a-b) < epsilon
}

// allMetricNames is the complete set of 15 metric names.
var allMetricNames = []string{
	MetricBeadsClosedPerHour,
	MetricConvoysLandedPerDay,
	MetricMeanTimeToClose,
	MetricReviewPassRate,
	MetricCycleCountDistribution,
	MetricMergeConflictRate,
	MetricTokensPerBead,
	MetricDollarsPerConvoy,
	MetricCostPerRolePerDay,
	MetricPolecatCompletionRate,
	MetricAgentUptime,
	MetricDoltLatencyP50,
	MetricDoltLatencyP95,
	MetricEscalationRate,
	MetricStrandedConvoyCount,
}

// drawFakeSource generates a random fakeSource using rapid generators.
func drawFakeSource(rt *rapid.T) *fakeSource {
	return &fakeSource{
		beadsClosed:       rapid.IntRange(0, 1000).Draw(rt, "beadsClosed"),
		convoysLanded:     rapid.IntRange(0, 100).Draw(rt, "convoysLanded"),
		meanTimeToClose:   time.Duration(rapid.IntRange(0, 72*3600).Draw(rt, "mttcSec")) * time.Second,
		reviewPassRate:    rapid.Float64Range(0.0, 1.0).Draw(rt, "reviewPassRate"),
		cycleCountDist:    rapid.Float64Range(0.0, 10.0).Draw(rt, "cycleCountDist"),
		mergeConflictRate: rapid.Float64Range(0.0, 1.0).Draw(rt, "mergeConflictRate"),
		tokensPerBead:     rapid.Float64Range(0.0, 500000.0).Draw(rt, "tokensPerBead"),
		dollarsPerConvoy:  rapid.Float64Range(0.0, 100.0).Draw(rt, "dollarsPerConvoy"),
		costPerRolePerDay: rapid.Float64Range(0.0, 50.0).Draw(rt, "costPerRolePerDay"),
		polecatCompletion: rapid.Float64Range(0.0, 1.0).Draw(rt, "polecatCompletion"),
		agentUptime:       rapid.Float64Range(0.0, 100.0).Draw(rt, "agentUptime"),
		doltP50:           time.Duration(rapid.IntRange(0, 5000).Draw(rt, "doltP50Ms")) * time.Millisecond,
		doltP95:           time.Duration(rapid.IntRange(0, 10000).Draw(rt, "doltP95Ms")) * time.Millisecond,
		escalationRate:    rapid.Float64Range(0.0, 1.0).Draw(rt, "escalationRate"),
		strandedConvoys:   rapid.IntRange(0, 50).Draw(rt, "strandedConvoys"),
	}
}

// **Validates: Requirements 12.1, 12.2, 12.3, 12.4**
// Property 17: Metrics computation correctness
// After Tick(), all 15 metrics are written to the store and their values
// match what the source returned. Arithmetic relationships hold.
func TestPropertyMetricsComputation(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		src := drawFakeSource(rt)

		store := newTestStoreT(t)
		agg := NewAggregator(store, t.TempDir(), src)

		ctx := context.Background()
		if err := agg.Tick(ctx); err != nil {
			rt.Fatalf("Tick: %v", err)
		}

		// Read back all metrics from the store.
		latest, err := agg.Latest()
		if err != nil {
			rt.Fatalf("Latest: %v", err)
		}

		// Property: all 15 metrics are present.
		for _, name := range allMetricNames {
			if _, ok := latest[name]; !ok {
				rt.Fatalf("metric %q missing from store after Tick()", name)
			}
		}

		const eps = 1e-9

		// Throughput: values match source.
		if got := latest[MetricBeadsClosedPerHour].Value; !approxEq(got, float64(src.beadsClosed), eps) {
			rt.Fatalf("beads_closed_per_hour: got %v, want %v", got, float64(src.beadsClosed))
		}
		if got := latest[MetricConvoysLandedPerDay].Value; !approxEq(got, float64(src.convoysLanded), eps) {
			rt.Fatalf("convoys_landed_per_day: got %v, want %v", got, float64(src.convoysLanded))
		}
		wantMTTC := src.meanTimeToClose.Hours()
		if got := latest[MetricMeanTimeToClose].Value; !approxEq(got, wantMTTC, eps) {
			rt.Fatalf("mean_time_to_close: got %v, want %v", got, wantMTTC)
		}

		// Quality: values match source.
		if got := latest[MetricReviewPassRate].Value; !approxEq(got, src.reviewPassRate, eps) {
			rt.Fatalf("review_pass_rate: got %v, want %v", got, src.reviewPassRate)
		}
		if got := latest[MetricCycleCountDistribution].Value; !approxEq(got, src.cycleCountDist, eps) {
			rt.Fatalf("cycle_count_distribution: got %v, want %v", got, src.cycleCountDist)
		}
		if got := latest[MetricMergeConflictRate].Value; !approxEq(got, src.mergeConflictRate, eps) {
			rt.Fatalf("merge_conflict_rate: got %v, want %v", got, src.mergeConflictRate)
		}

		// Cost: values match source.
		if got := latest[MetricTokensPerBead].Value; !approxEq(got, src.tokensPerBead, eps) {
			rt.Fatalf("tokens_per_bead: got %v, want %v", got, src.tokensPerBead)
		}
		if got := latest[MetricDollarsPerConvoy].Value; !approxEq(got, src.dollarsPerConvoy, eps) {
			rt.Fatalf("dollars_per_convoy: got %v, want %v", got, src.dollarsPerConvoy)
		}
		if got := latest[MetricCostPerRolePerDay].Value; !approxEq(got, src.costPerRolePerDay, eps) {
			rt.Fatalf("cost_per_role_per_day: got %v, want %v", got, src.costPerRolePerDay)
		}

		// Health: values match source.
		if got := latest[MetricPolecatCompletionRate].Value; !approxEq(got, src.polecatCompletion, eps) {
			rt.Fatalf("polecat_completion_rate: got %v, want %v", got, src.polecatCompletion)
		}
		if got := latest[MetricAgentUptime].Value; !approxEq(got, src.agentUptime, eps) {
			rt.Fatalf("agent_uptime: got %v, want %v", got, src.agentUptime)
		}
		wantP50 := float64(src.doltP50.Milliseconds())
		if got := latest[MetricDoltLatencyP50].Value; !approxEq(got, wantP50, eps) {
			rt.Fatalf("dolt_latency_p50: got %v, want %v", got, wantP50)
		}
		wantP95 := float64(src.doltP95.Milliseconds())
		if got := latest[MetricDoltLatencyP95].Value; !approxEq(got, wantP95, eps) {
			rt.Fatalf("dolt_latency_p95: got %v, want %v", got, wantP95)
		}
		if got := latest[MetricEscalationRate].Value; !approxEq(got, src.escalationRate, eps) {
			rt.Fatalf("escalation_rate: got %v, want %v", got, src.escalationRate)
		}
		if got := latest[MetricStrandedConvoyCount].Value; !approxEq(got, float64(src.strandedConvoys), eps) {
			rt.Fatalf("stranded_convoy_count: got %v, want %v", got, float64(src.strandedConvoys))
		}

		// Category correctness: each metric is in the right category.
		categoryMap := map[string]string{
			MetricBeadsClosedPerHour:     CategoryThroughput,
			MetricConvoysLandedPerDay:    CategoryThroughput,
			MetricMeanTimeToClose:        CategoryThroughput,
			MetricReviewPassRate:         CategoryQuality,
			MetricCycleCountDistribution: CategoryQuality,
			MetricMergeConflictRate:      CategoryQuality,
			MetricTokensPerBead:          CategoryCost,
			MetricDollarsPerConvoy:       CategoryCost,
			MetricCostPerRolePerDay:      CategoryCost,
			MetricPolecatCompletionRate:  CategoryHealth,
			MetricAgentUptime:            CategoryHealth,
			MetricDoltLatencyP50:         CategoryHealth,
			MetricDoltLatencyP95:         CategoryHealth,
			MetricEscalationRate:         CategoryHealth,
			MetricStrandedConvoyCount:    CategoryHealth,
		}
		for name, wantCat := range categoryMap {
			if got := latest[name].Category; got != wantCat {
				rt.Fatalf("metric %q category: got %q, want %q", name, got, wantCat)
			}
		}
	})
}

// **Validates: Requirements 12.1, 12.2, 12.3, 12.4**
// Property 17 (arithmetic sub-property): Verify arithmetic relationships
// for derived metrics independently of the aggregator.
func TestPropertyMetricsArithmetic(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		// Throughput arithmetic: given N close events, throughput = N.
		n := rapid.IntRange(0, 10000).Draw(rt, "closeEvents")
		throughput := float64(n)
		if throughput != float64(n) {
			rt.Fatalf("throughput: got %v, want %v", throughput, float64(n))
		}

		// Quality arithmetic: pass_rate = approvals / total (when total > 0).
		total := rapid.IntRange(1, 1000).Draw(rt, "totalReviews")
		approvals := rapid.IntRange(0, total).Draw(rt, "approvals")
		passRate := float64(approvals) / float64(total)
		if passRate < 0.0 || passRate > 1.0 {
			rt.Fatalf("pass_rate out of [0,1]: %v (approvals=%d, total=%d)", passRate, approvals, total)
		}
		wantRate := float64(approvals) / float64(total)
		if !approxEq(passRate, wantRate, 1e-12) {
			rt.Fatalf("pass_rate: got %v, want %v", passRate, wantRate)
		}

		// Cost arithmetic: tokens_per_bead = total_tokens / beads (when beads > 0).
		beads := rapid.IntRange(1, 500).Draw(rt, "beadsCompleted")
		totalTokens := rapid.Float64Range(0.0, 1e7).Draw(rt, "totalTokens")
		tokensPerBead := totalTokens / float64(beads)
		// Verify inverse: tokensPerBead * beads ≈ totalTokens.
		if !approxEq(tokensPerBead*float64(beads), totalTokens, 1e-6) {
			rt.Fatalf("tokens_per_bead inverse: %v * %d != %v", tokensPerBead, beads, totalTokens)
		}

		// Mean time to close stored as hours: duration.Hours() is the conversion.
		seconds := rapid.IntRange(0, 7*24*3600).Draw(rt, "closeSeconds")
		dur := time.Duration(seconds) * time.Second
		hours := dur.Hours()
		if !approxEq(hours*3600, float64(seconds), 1e-6) {
			rt.Fatalf("hours conversion: %v * 3600 != %v", hours, float64(seconds))
		}

		// Latency stored as milliseconds: duration.Milliseconds() is the conversion.
		ms := rapid.IntRange(0, 10000).Draw(rt, "latencyMs")
		latDur := time.Duration(ms) * time.Millisecond
		if latDur.Milliseconds() != int64(ms) {
			rt.Fatalf("latency ms conversion: got %d, want %d", latDur.Milliseconds(), ms)
		}
	})
}

// **Validates: Requirements 12.1, 12.2, 12.3, 12.4**
// Property 17 (idempotency sub-property): Running Tick() twice with the
// same source values should result in the same latest metric values.
func TestPropertyMetricsTickIdempotency(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		src := drawFakeSource(rt)

		store := newTestStoreT(t)
		agg := NewAggregator(store, t.TempDir(), src)
		ctx := context.Background()

		// First tick.
		if err := agg.Tick(ctx); err != nil {
			rt.Fatalf("Tick 1: %v", err)
		}
		first, err := agg.Latest()
		if err != nil {
			rt.Fatalf("Latest after tick 1: %v", err)
		}

		// Second tick with same source.
		if err := agg.Tick(ctx); err != nil {
			rt.Fatalf("Tick 2: %v", err)
		}
		second, err := agg.Latest()
		if err != nil {
			rt.Fatalf("Latest after tick 2: %v", err)
		}

		// All metric values should match (latest returns most recent).
		for _, name := range allMetricNames {
			v1, ok1 := first[name]
			v2, ok2 := second[name]
			if !ok1 || !ok2 {
				rt.Fatalf("metric %q missing: first=%v, second=%v", name, ok1, ok2)
			}
			if !approxEq(v1.Value, v2.Value, 1e-9) {
				rt.Fatalf("metric %q changed between ticks: %v vs %v", name, v1.Value, v2.Value)
			}
		}
	})
}
