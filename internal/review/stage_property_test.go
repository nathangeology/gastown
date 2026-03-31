package review

// Feature: agent-envelopes, Property 16: Static analysis verdict correctness

import (
	"context"
	"os"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// cmdForBool returns "true" (exit 0) when pass is true, "false" (exit 1) when pass is false.
// These are standard Unix commands available on macOS and Linux.
func cmdForBool(pass bool) string {
	if pass {
		return "true"
	}
	return "false"
}

// **Validates: Requirements 11.2, 11.3**
// Property 16: Static analysis verdict correctness
// For any set of static analysis check results, if all checks pass then the
// ReviewResult verdict SHALL be APPROVE with no findings; if any check fails
// then the verdict SHALL be REQUEST_CHANGES with at least one finding
// containing the failing check output.
func TestPropertyStaticAnalysisVerdict(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		lintPass := rapid.Bool().Draw(t, "lintPass")
		testPass := rapid.Bool().Draw(t, "testPass")
		typecheckPass := rapid.Bool().Draw(t, "typecheckPass")

		stage := &StaticAnalysisStage{
			LintCmd:      cmdForBool(lintPass),
			TestCmd:      cmdForBool(testPass),
			TypeCheckCmd: cmdForBool(typecheckPass),
			Timeout:      5 * time.Second,
		}

		tmpDir, err := os.MkdirTemp("", "static-analysis-test-*")
		if err != nil {
			t.Fatalf("failed to create temp dir: %v", err)
		}
		defer os.RemoveAll(tmpDir)

		input := StageInput{
			Diff:    "dummy diff",
			Branch:  "test-branch",
			IssueID: "test-issue",
			RigName: "test-rig",
			WorkDir: tmpDir,
		}

		result, err := stage.Run(context.Background(), input)
		if err != nil {
			t.Fatalf("Run returned unexpected error: %v", err)
		}

		allPass := lintPass && testPass && typecheckPass

		if allPass {
			// Requirement 11.2: all checks pass → APPROVE with no findings
			if result.Verdict != VerdictApprove {
				t.Fatalf("expected APPROVE when all checks pass, got %s", result.Verdict)
			}
			if len(result.Findings) != 0 {
				t.Fatalf("expected no findings when all checks pass, got %d", len(result.Findings))
			}
		} else {
			// Requirement 11.3: any check fails → REQUEST_CHANGES with findings
			if result.Verdict != VerdictRequestChanges {
				t.Fatalf("expected REQUEST_CHANGES when a check fails (lint=%v test=%v typecheck=%v), got %s",
					lintPass, testPass, typecheckPass, result.Verdict)
			}
			if len(result.Findings) == 0 {
				t.Fatalf("expected at least one finding when a check fails (lint=%v test=%v typecheck=%v)",
					lintPass, testPass, typecheckPass)
			}

			// Count how many checks failed and verify we get at least that many findings.
			failCount := 0
			if !lintPass {
				failCount++
			}
			if !testPass {
				failCount++
			}
			if !typecheckPass {
				failCount++
			}
			if len(result.Findings) < failCount {
				t.Fatalf("expected at least %d findings for %d failed checks, got %d",
					failCount, failCount, len(result.Findings))
			}

			// Each finding must have a non-empty description.
			for i, f := range result.Findings {
				if f.Description == "" {
					t.Fatalf("finding[%d] has empty description", i)
				}
				if f.Severity == "" {
					t.Fatalf("finding[%d] has empty severity", i)
				}
			}
		}

		// Stage name must always be "static_analysis".
		if result.StageName != "static_analysis" {
			t.Fatalf("expected stage name 'static_analysis', got %q", result.StageName)
		}

		// Duration must be non-negative.
		if result.Duration < 0 {
			t.Fatalf("expected non-negative duration, got %v", result.Duration)
		}
	})
}
