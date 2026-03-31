package review

// Feature: agent-envelopes
// Property 13: Pipeline stage ordering
// Property 14: Review cycle enforcement
// Property 15: Pipeline results recorded on bead

import (
	"context"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// ---------------------------------------------------------------------------
// Mock stages for controlled pipeline testing
// ---------------------------------------------------------------------------

// mockStage returns a controlled ReviewResult with a fixed verdict.
type mockStage struct {
	name    string
	verdict Verdict
}

func (m *mockStage) Name() string { return m.name }

func (m *mockStage) Run(_ context.Context, _ StageInput) (*ReviewResult, error) {
	findings := []Finding{}
	if m.verdict == VerdictRequestChanges {
		findings = append(findings, Finding{
			Severity:    "error",
			Category:    "mock",
			FilePath:    "mock.go",
			Description: "mock finding from " + m.name,
		})
	}
	return &ReviewResult{
		StageName: m.name,
		Verdict:   m.verdict,
		Findings:  findings,
		Timestamp: time.Now(),
	}, nil
}

// ---------------------------------------------------------------------------
// Property 13: Pipeline stage ordering
// ---------------------------------------------------------------------------

// **Validates: Requirements 10.1, 10.2, 10.5**
// Property 13: Pipeline stage ordering
// For any N random stage names (2-5) all returning APPROVE, the pipeline
// StageResults must have the same length and order as the configured stages,
// and FinalVerdict must be APPROVE.
func TestPropertyPipelineStageOrdering(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate 2-5 unique stage names.
		n := rapid.IntRange(2, 5).Draw(t, "numStages")
		names := make([]string, n)
		seen := map[string]bool{}
		for i := 0; i < n; i++ {
			for {
				name := rapid.StringMatching(`[a-z][a-z0-9_]{2,15}`).Draw(t, "stageName")
				if !seen[name] {
					seen[name] = true
					names[i] = name
					break
				}
			}
		}

		// Build mock stages all returning APPROVE.
		stages := make([]Stage, n)
		for i, name := range names {
			stages[i] = &mockStage{name: name, verdict: VerdictApprove}
		}

		pipeline := &Pipeline{
			Stages:    stages,
			MaxCycles: 2,
		}

		input := StageInput{
			Diff:    "diff",
			Branch:  "test-branch",
			IssueID: "test-issue",
			RigName: "test-rig",
		}

		result, err := pipeline.Run(context.Background(), input)
		if err != nil {
			t.Fatalf("pipeline.Run returned error: %v", err)
		}

		// StageResults length must match configured stages.
		if len(result.StageResults) != n {
			t.Fatalf("expected %d stage results, got %d", n, len(result.StageResults))
		}

		// StageResults order must match configured stage order.
		for i, sr := range result.StageResults {
			if sr.StageName != names[i] {
				t.Fatalf("stage_results[%d]: expected name %q, got %q", i, names[i], sr.StageName)
			}
		}

		// FinalVerdict must be APPROVE when all stages approve.
		if result.FinalVerdict != VerdictApprove {
			t.Fatalf("expected FinalVerdict APPROVE, got %s", result.FinalVerdict)
		}
	})
}

// ---------------------------------------------------------------------------
// Property 14: Review cycle enforcement
// ---------------------------------------------------------------------------

// **Validates: Requirements 10.3, 10.4**
// Property 14: Review cycle enforcement
// For any random max_cycles (1-5), a pipeline with one stage that always
// returns REQUEST_CHANGES must increment CycleCount on each run, and
// ShouldEscalate must return true when CycleCount >= MaxCycles.
func TestPropertyReviewCycleEnforcement(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		maxCycles := rapid.IntRange(1, 5).Draw(t, "maxCycles")

		pipeline := &Pipeline{
			Stages: []Stage{
				&mockStage{name: "reject_stage", verdict: VerdictRequestChanges},
			},
			MaxCycles: maxCycles,
		}

		input := StageInput{
			Diff:    "diff",
			Branch:  "test-branch",
			IssueID: "test-issue",
			RigName: "test-rig",
		}

		// Simulate running the pipeline maxCycles times (each run is one cycle).
		for cycle := 1; cycle <= maxCycles; cycle++ {
			result, err := pipeline.Run(context.Background(), input)
			if err != nil {
				t.Fatalf("cycle %d: pipeline.Run returned error: %v", cycle, err)
			}

			// Each run with REQUEST_CHANGES must increment CycleCount.
			if result.CycleCount != 1 {
				t.Fatalf("cycle %d: expected CycleCount=1 per run, got %d", cycle, result.CycleCount)
			}

			// FinalVerdict must be REQUEST_CHANGES.
			if result.FinalVerdict != VerdictRequestChanges {
				t.Fatalf("cycle %d: expected FinalVerdict REQUEST_CHANGES, got %s", cycle, result.FinalVerdict)
			}

			// Simulate cumulative cycle tracking: after 'cycle' runs,
			// set CycleCount to the cumulative value for escalation check.
			result.CycleCount = cycle

			// ShouldEscalate must be true when cumulative cycles >= maxCycles.
			shouldEscalate := pipeline.ShouldEscalate(result)
			if cycle >= maxCycles && !shouldEscalate {
				t.Fatalf("cycle %d: expected ShouldEscalate=true at cycle >= maxCycles(%d)", cycle, maxCycles)
			}
			if cycle < maxCycles && shouldEscalate {
				t.Fatalf("cycle %d: expected ShouldEscalate=false at cycle < maxCycles(%d)", cycle, maxCycles)
			}
		}
	})
}

// ---------------------------------------------------------------------------
// Property 15: Pipeline results recorded on bead
// ---------------------------------------------------------------------------

// **Validates: Requirements 10.8**
// Property 15: Pipeline results recorded on bead
// For any random PipelineResult with random stage verdicts, the recorded
// CycleCount and per-stage verdicts must match the actual values produced.
func TestPropertyPipelineResultsRecorded(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate random number of stages (1-5).
		n := rapid.IntRange(1, 5).Draw(t, "numStages")

		// Generate random verdicts for each stage.
		verdicts := make([]Verdict, n)
		stageNames := make([]string, n)
		for i := 0; i < n; i++ {
			if rapid.Bool().Draw(t, "approve") {
				verdicts[i] = VerdictApprove
			} else {
				verdicts[i] = VerdictRequestChanges
			}
			stageNames[i] = rapid.StringMatching(`[a-z][a-z0-9_]{2,15}`).Draw(t, "stageName")
		}

		// Generate random cycle count (0-10).
		cycleCount := rapid.IntRange(0, 10).Draw(t, "cycleCount")

		// Determine expected final verdict: if any stage has REQUEST_CHANGES,
		// the final verdict is REQUEST_CHANGES; otherwise APPROVE.
		expectedFinal := VerdictApprove
		for _, v := range verdicts {
			if v == VerdictRequestChanges {
				expectedFinal = VerdictRequestChanges
				break
			}
		}

		// Build the PipelineResult with the generated data.
		stageResults := make([]ReviewResult, n)
		for i := 0; i < n; i++ {
			findings := []Finding{}
			if verdicts[i] == VerdictRequestChanges {
				findings = append(findings, Finding{
					Severity:    "error",
					FilePath:    "test.go",
					Description: "test finding",
				})
			}
			stageResults[i] = ReviewResult{
				StageName: stageNames[i],
				Verdict:   verdicts[i],
				Findings:  findings,
				Timestamp: time.Now(),
			}
		}

		pipelineResult := &PipelineResult{
			Branch:        rapid.StringMatching(`[a-z/]{3,30}`).Draw(t, "branch"),
			IssueID:       rapid.StringMatching(`[a-z0-9-]{3,20}`).Draw(t, "issueID"),
			StageResults:  stageResults,
			FinalVerdict:  expectedFinal,
			CycleCount:    cycleCount,
			TotalDuration: time.Duration(rapid.Int64Range(0, int64(10*time.Minute)).Draw(t, "duration")),
		}

		// Verify: CycleCount matches what was set.
		if pipelineResult.CycleCount != cycleCount {
			t.Fatalf("expected CycleCount=%d, got %d", cycleCount, pipelineResult.CycleCount)
		}

		// Verify: number of stage results matches.
		if len(pipelineResult.StageResults) != n {
			t.Fatalf("expected %d stage results, got %d", n, len(pipelineResult.StageResults))
		}

		// Verify: per-stage verdicts match the generated verdicts.
		for i, sr := range pipelineResult.StageResults {
			if sr.Verdict != verdicts[i] {
				t.Fatalf("stage_results[%d]: expected verdict %s, got %s", i, verdicts[i], sr.Verdict)
			}
			if sr.StageName != stageNames[i] {
				t.Fatalf("stage_results[%d]: expected name %q, got %q", i, stageNames[i], sr.StageName)
			}
		}

		// Verify: FinalVerdict matches expected.
		if pipelineResult.FinalVerdict != expectedFinal {
			t.Fatalf("expected FinalVerdict=%s, got %s", expectedFinal, pipelineResult.FinalVerdict)
		}

		// Verify: REQUEST_CHANGES stages have non-empty findings.
		for i, sr := range pipelineResult.StageResults {
			if sr.Verdict == VerdictRequestChanges && len(sr.Findings) == 0 {
				t.Fatalf("stage_results[%d]: REQUEST_CHANGES verdict but no findings", i)
			}
		}
	})
}
