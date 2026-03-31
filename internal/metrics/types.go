package metrics

import "time"

// Metric category constants.
const (
	CategoryThroughput = "throughput"
	CategoryQuality    = "quality"
	CategoryCost       = "cost"
	CategoryHealth     = "health"
)

// Throughput metric name constants (Requirement 12.1).
const (
	MetricBeadsClosedPerHour = "beads_closed_per_hour"
	MetricConvoysLandedPerDay = "convoys_landed_per_day"
	MetricMeanTimeToClose    = "mean_time_to_close"
)

// Quality metric name constants (Requirement 12.2).
const (
	MetricReviewPassRate          = "review_pass_rate"
	MetricCycleCountDistribution  = "cycle_count_distribution"
	MetricMergeConflictRate       = "merge_conflict_rate"
)

// Cost metric name constants (Requirement 12.3).
const (
	MetricTokensPerBead     = "tokens_per_bead"
	MetricDollarsPerConvoy  = "dollars_per_convoy"
	MetricCostPerRolePerDay = "cost_per_role_per_day"
)

// Health metric name constants (Requirement 12.4).
const (
	MetricPolecatCompletionRate = "polecat_completion_rate"
	MetricAgentUptime           = "agent_uptime"
	MetricDoltLatencyP50        = "dolt_latency_p50"
	MetricDoltLatencyP95        = "dolt_latency_p95"
	MetricEscalationRate        = "escalation_rate"
	MetricStrandedConvoyCount   = "stranded_convoy_count"
)

// MetricPoint is a single metric data point.
type MetricPoint struct {
	Timestamp time.Time         `json:"timestamp"`
	Category  string            `json:"category"`
	Name      string            `json:"name"`
	Value     float64           `json:"value"`
	Labels    map[string]string `json:"labels"`
}

// MetricSnapshot is a point-in-time snapshot of all metrics.
type MetricSnapshot struct {
	Timestamp time.Time              `json:"timestamp"`
	Metrics   map[string]MetricPoint `json:"metrics"`
}

// MetricsSummary groups the latest values for each metric category.
type MetricsSummary struct {
	Throughput map[string]MetricPoint `json:"throughput"`
	Quality    map[string]MetricPoint `json:"quality"`
	Cost       map[string]MetricPoint `json:"cost"`
	Health     map[string]MetricPoint `json:"health"`
}
