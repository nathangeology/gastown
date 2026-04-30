package review

import "time"

// Verdict is the outcome of a review stage.
type Verdict string

const (
	VerdictApprove        Verdict = "APPROVE"
	VerdictRequestChanges Verdict = "REQUEST_CHANGES"
)

// Finding represents a single issue found during review.
type Finding struct {
	Severity    string `json:"severity"` // "error", "warning", "info"
	Category    string `json:"category,omitempty"`
	FilePath    string `json:"file_path"`
	LineStart   int    `json:"line_start,omitempty"`
	LineEnd     int    `json:"line_end,omitempty"`
	Description string `json:"description"`
}

// ReviewResult is the typed output of every review stage.
type ReviewResult struct {
	StageID   string        `json:"stage_id"`
	StageName string        `json:"stage_name"`
	Verdict   Verdict       `json:"verdict"`
	Findings  []Finding     `json:"findings"`
	Feedback  string        `json:"feedback,omitempty"`
	Duration  time.Duration `json:"duration"`
	Timestamp time.Time     `json:"timestamp"`
}

// PipelineResult is the aggregate result of all stages.
type PipelineResult struct {
	Branch        string         `json:"branch"`
	IssueID       string         `json:"issue_id"`
	StageResults  []ReviewResult `json:"stage_results"`
	FinalVerdict  Verdict        `json:"final_verdict"`
	CycleCount    int            `json:"cycle_count"`
	TotalDuration time.Duration  `json:"total_duration"`
}
