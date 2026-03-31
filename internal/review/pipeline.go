package review

import (
	"context"
	"time"
)

// DefaultMaxCycles is the default maximum number of review cycles before
// escalating to human review.
const DefaultMaxCycles = 2

// Pipeline orchestrates the sequential execution of review stages.
type Pipeline struct {
	Stages    []Stage
	MaxCycles int // default 2
}

// NewPipeline creates a Pipeline from a PipelineConfig, instantiating the
// appropriate stages based on the configured stage names. If cfg is nil,
// returns nil. An LLMCaller must be provided for LLM-backed stages; pass
// nil if only static_analysis is configured.
func NewPipeline(cfg *PipelineConfig, llm LLMCaller) *Pipeline {
	if cfg == nil {
		return nil
	}

	maxCycles := cfg.MaxCycles
	if maxCycles <= 0 {
		maxCycles = DefaultMaxCycles
	}

	var stages []Stage
	for _, name := range cfg.Stages {
		switch name {
		case "static_analysis":
			timeout := defaultStaticTimeout
			if cfg.StaticTimeout != "" {
				if d, err := time.ParseDuration(cfg.StaticTimeout); err == nil && d > 0 {
					timeout = d
				}
			}
			stages = append(stages, &StaticAnalysisStage{
				LintCmd:      cfg.LintCmd,
				TestCmd:      cfg.TestCmd,
				TypeCheckCmd: cfg.TypeCheckCmd,
				Timeout:      timeout,
			})
		case "security_reviewer":
			if llm != nil {
				stages = append(stages, NewSecurityReviewer(llm))
			}
		case "quality_reviewer":
			if llm != nil {
				stages = append(stages, NewQualityReviewer(llm))
			}
		}
	}

	return &Pipeline{
		Stages:    stages,
		MaxCycles: maxCycles,
	}
}

// Run executes all stages in order. Returns on first REQUEST_CHANGES
// or after all stages APPROVE.
//
// Logic:
//  1. Initialize PipelineResult with branch, issue_id from input.
//  2. For each stage in order:
//     a. Run the stage.
//     b. Append the ReviewResult to StageResults.
//     c. If verdict is REQUEST_CHANGES:
//     - Increment CycleCount.
//     - If CycleCount >= MaxCycles: set FinalVerdict to REQUEST_CHANGES (escalate to human).
//     - Else: set FinalVerdict to REQUEST_CHANGES (feedback to polecat).
//     - Return immediately.
//  3. If all stages APPROVE: set FinalVerdict to APPROVE.
//  4. Return PipelineResult.
func (p *Pipeline) Run(ctx context.Context, input StageInput) (*PipelineResult, error) {
	start := time.Now()

	result := &PipelineResult{
		Branch:  input.Branch,
		IssueID: input.IssueID,
	}

	for _, stage := range p.Stages {
		stageResult, err := stage.Run(ctx, input)
		if err != nil {
			return nil, err
		}

		result.StageResults = append(result.StageResults, *stageResult)

		if stageResult.Verdict == VerdictRequestChanges {
			result.CycleCount++
			result.FinalVerdict = VerdictRequestChanges
			result.TotalDuration = time.Since(start)
			return result, nil
		}
	}

	// All stages approved.
	result.FinalVerdict = VerdictApprove
	result.TotalDuration = time.Since(start)
	return result, nil
}

// ShouldEscalate returns true if the pipeline result indicates that the
// review should be escalated to a human rather than sending feedback back
// to the polecat. This happens when CycleCount >= MaxCycles.
func (p *Pipeline) ShouldEscalate(result *PipelineResult) bool {
	return result.CycleCount >= p.MaxCycles
}
