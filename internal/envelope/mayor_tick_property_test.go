package envelope

// Feature: agent-envelopes, Property 9: Tick report completeness

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/steveyegge/gastown/internal/metrics"
	"pgregory.net/rapid"
)

// fakeTickSource is a controllable TickSource for property testing.
type fakeTickSource struct {
	convoys     []ConvoyStatus
	escalations int
	health      map[string]string
}

func (f *fakeTickSource) OpenConvoys(_ context.Context) ([]ConvoyStatus, error) {
	return f.convoys, nil
}

func (f *fakeTickSource) PendingEscalations(_ context.Context) (int, error) {
	return f.escalations, nil
}

func (f *fakeTickSource) AgentHealth(_ context.Context) (map[string]string, error) {
	return f.health, nil
}

// newTestMetricsStore creates a temporary SQLite-backed metrics store for testing.
func newTestMetricsStore(tb testing.TB) *metrics.Store {
	tb.Helper()
	dbPath := filepath.Join(tb.TempDir(), "test_metrics.db")
	store, err := metrics.NewStore(dbPath)
	if err != nil {
		tb.Fatalf("NewStore: %v", err)
	}
	tb.Cleanup(func() { store.Close() })
	return store
}

// drawConvoyStatuses generates a random slice of ConvoyStatus values.
func drawConvoyStatuses(rt *rapid.T) []ConvoyStatus {
	n := rapid.IntRange(0, 10).Draw(rt, "convoyCount")
	statuses := []string{"open", "stranded", "in_progress", "completed"}
	convoys := make([]ConvoyStatus, n)
	for i := range convoys {
		convoys[i] = ConvoyStatus{
			ID:       rapid.StringMatching(`cv-[a-z0-9]{4,8}`).Draw(rt, "convoyID"),
			Status:   rapid.SampledFrom(statuses).Draw(rt, "convoyStatus"),
			Progress: rapid.StringMatching(`[0-9]{1,2}/[0-9]{1,2}`).Draw(rt, "convoyProgress"),
		}
	}
	return convoys
}

// drawAgentHealth generates a random agent name → health status map.
func drawAgentHealth(rt *rapid.T) map[string]string {
	n := rapid.IntRange(0, 8).Draw(rt, "agentCount")
	healthStatuses := []string{"healthy", "stalled", "zombie", "idle"}
	health := make(map[string]string, n)
	for i := 0; i < n; i++ {
		name := rapid.StringMatching(`[a-z]{3,10}`).Draw(rt, "agentName")
		status := rapid.SampledFrom(healthStatuses).Draw(rt, "agentHealthStatus")
		health[name] = status
	}
	return health
}

// drawFakeTickSource generates a random fakeTickSource.
func drawFakeTickSource(rt *rapid.T) *fakeTickSource {
	return &fakeTickSource{
		convoys:     drawConvoyStatuses(rt),
		escalations: rapid.IntRange(0, 50).Draw(rt, "escalationCount"),
		health:      drawAgentHealth(rt),
	}
}

// **Validates: Requirements 4.2, 4.3, 4.4, 4.5, 4.7**
// Property 9: Tick report completeness
// Generate random sets of open convoys, pending escalations, and agent states;
// verify TickReport contains non-nil metrics, convoy statuses covering all
// convoys, correct escalation count, and agent health covering all agents.
func TestPropertyTickReportCompleteness(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		src := drawFakeTickSource(rt)

		// Create a real metrics aggregator with a temp SQLite store.
		store := newTestMetricsStore(t)
		agg := metrics.NewAggregator(store, t.TempDir(), nil)

		tick := &MayorTick{
			Cadence:    DefaultCadence,
			Aggregator: agg,
			Registry:   NewDefaultRegistry(),
			Source:     src,
			Judge:      nil, // no LLM judge needed for this property
		}

		ctx := context.Background()
		report, err := tick.Run(ctx)
		if err != nil {
			rt.Fatalf("MayorTick.Run: %v", err)
		}

		// Property: report.Metrics is non-nil (Requirement 4.2).
		if report.Metrics == nil {
			rt.Fatal("report.Metrics is nil")
		}

		// Property: report.ConvoyStatuses covers all convoys from the source (Requirement 4.3).
		if len(report.ConvoyStatuses) != len(src.convoys) {
			rt.Fatalf("convoy count mismatch: got %d, want %d",
				len(report.ConvoyStatuses), len(src.convoys))
		}
		srcConvoyIDs := make(map[string]bool, len(src.convoys))
		for _, c := range src.convoys {
			srcConvoyIDs[c.ID] = true
		}
		for _, c := range report.ConvoyStatuses {
			if !srcConvoyIDs[c.ID] {
				rt.Fatalf("unexpected convoy ID in report: %q", c.ID)
			}
		}

		// Property: report.EscalationCount matches the source (Requirement 4.4).
		if report.EscalationCount != src.escalations {
			rt.Fatalf("escalation count mismatch: got %d, want %d",
				report.EscalationCount, src.escalations)
		}

		// Property: report.AgentHealth covers all agents from the source (Requirement 4.5).
		if len(report.AgentHealth) != len(src.health) {
			rt.Fatalf("agent health count mismatch: got %d, want %d",
				len(report.AgentHealth), len(src.health))
		}
		for agent, wantStatus := range src.health {
			gotStatus, ok := report.AgentHealth[agent]
			if !ok {
				rt.Fatalf("agent %q missing from report.AgentHealth", agent)
			}
			if gotStatus != wantStatus {
				rt.Fatalf("agent %q health: got %q, want %q", agent, gotStatus, wantStatus)
			}
		}

		// Property: report.Duration is non-negative (Requirement 4.7).
		if report.Duration < 0 {
			rt.Fatalf("report.Duration is negative: %v", report.Duration)
		}
	})
}
