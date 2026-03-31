package envelope

import "time"

// WitnessHealthReport is the typed output of a Witness health check.
type WitnessHealthReport struct {
	PolecatCount int      `json:"polecat_count"`
	WorkingCount int      `json:"working_count"`
	IdleCount    int      `json:"idle_count"`
	StalledCount int      `json:"stalled_count"`
	ZombieCount  int      `json:"zombie_count"`
	ActionsTaken []string `json:"actions_taken"`
}

// DeaconPatrolReport is the typed output of a Deacon patrol cycle.
type DeaconPatrolReport struct {
	ChecksPerformed []string `json:"checks_performed"`
	IssuesDetected  []string `json:"issues_detected"`
	ActionsTaken    []string `json:"actions_taken"`
	Escalations     []string `json:"escalations_created"`
}

// ConvoyStatus summarises the state of a single convoy.
type ConvoyStatus struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Progress string `json:"progress"`
}

// TickReport is the typed output of each Mayor tick.
type TickReport struct {
	Timestamp       time.Time          `json:"timestamp"`
	Metrics         map[string]float64 `json:"metrics"`
	ConvoyStatuses  []ConvoyStatus     `json:"convoy_statuses"`
	EscalationCount int                `json:"escalation_count"`
	AgentHealth     map[string]string  `json:"agent_health"`
	LLMDecisions    []string           `json:"llm_decisions,omitempty"`
	Duration        time.Duration      `json:"duration"`
}
