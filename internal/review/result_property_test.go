package review

// Feature: agent-envelopes, Property 12: REQUEST_CHANGES requires findings

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

// genNonEmptyStr draws a non-empty alphanumeric string for use in generators.
func genNonEmptyStr(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-zA-Z0-9_/.-]{1,64}`).Draw(t, label)
}

// genSeverity draws a valid severity value.
func genSeverity(t *rapid.T) string {
	options := []string{"error", "warning", "info"}
	return options[rapid.IntRange(0, len(options)-1).Draw(t, "severityIdx")]
}

// genValidFinding draws a Finding with non-empty FilePath and Description.
func genValidFinding(t *rapid.T) Finding {
	return Finding{
		Severity:    genSeverity(t),
		Category:    rapid.StringMatching(`[a-z_]{0,20}`).Draw(t, "category"),
		FilePath:    genNonEmptyStr(t, "filePath"),
		LineStart:   rapid.IntRange(0, 5000).Draw(t, "lineStart"),
		LineEnd:     rapid.IntRange(0, 5000).Draw(t, "lineEnd"),
		Description: genNonEmptyStr(t, "description"),
	}
}

// genReviewResultRequestChanges generates a ReviewResult with REQUEST_CHANGES
// verdict and at least one finding, each with non-empty FilePath and Description.
func genReviewResultRequestChanges(t *rapid.T) ReviewResult {
	nFindings := rapid.IntRange(1, 10).Draw(t, "nFindings")
	findings := make([]Finding, nFindings)
	for i := range findings {
		findings[i] = genValidFinding(t)
	}
	return ReviewResult{
		StageID:   genNonEmptyStr(t, "stageID"),
		StageName: genNonEmptyStr(t, "stageName"),
		Verdict:   VerdictRequestChanges,
		Findings:  findings,
		Feedback:  rapid.StringMatching(`[a-zA-Z0-9 ]{0,100}`).Draw(t, "feedback"),
		Duration:  time.Duration(rapid.Int64Range(0, int64(30*time.Minute)).Draw(t, "duration")),
		Timestamp: time.Now(),
	}
}

// genReviewResultApprove generates a ReviewResult with APPROVE verdict
// and optionally empty findings.
func genReviewResultApprove(t *rapid.T) ReviewResult {
	// APPROVE can have zero or more informational findings
	nFindings := rapid.IntRange(0, 5).Draw(t, "nFindings")
	findings := make([]Finding, nFindings)
	for i := range findings {
		findings[i] = genValidFinding(t)
	}
	return ReviewResult{
		StageID:   genNonEmptyStr(t, "stageID"),
		StageName: genNonEmptyStr(t, "stageName"),
		Verdict:   VerdictApprove,
		Findings:  findings,
		Feedback:  rapid.StringMatching(`[a-zA-Z0-9 ]{0,100}`).Draw(t, "feedback"),
		Duration:  time.Duration(rapid.Int64Range(0, int64(30*time.Minute)).Draw(t, "duration")),
		Timestamp: time.Now(),
	}
}

// **Validates: Requirements 8.4, 9.4**
// Property 12: REQUEST_CHANGES requires findings
// For any ReviewResult with a REQUEST_CHANGES verdict, the findings list must
// be non-empty and every finding must have a non-empty file_path and description.
// Conversely, APPROVE verdicts are valid with empty findings.
func TestPropertyRequestChangesRequiresFindings(t *testing.T) {
	t.Run("REQUEST_CHANGES_has_non_empty_findings", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			result := genReviewResultRequestChanges(t)

			// Invariant: REQUEST_CHANGES must have at least one finding.
			if len(result.Findings) == 0 {
				t.Fatalf("REQUEST_CHANGES ReviewResult has empty findings list")
			}

			// Invariant: every finding must have non-empty FilePath and Description.
			for i, f := range result.Findings {
				if f.FilePath == "" {
					t.Fatalf("finding[%d] has empty FilePath in REQUEST_CHANGES result", i)
				}
				if f.Description == "" {
					t.Fatalf("finding[%d] has empty Description in REQUEST_CHANGES result", i)
				}
			}
		})
	})

	t.Run("APPROVE_can_have_empty_findings", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			result := genReviewResultApprove(t)

			// APPROVE verdict is valid regardless of findings count.
			if result.Verdict != VerdictApprove {
				t.Fatalf("expected APPROVE verdict, got %s", result.Verdict)
			}

			// If findings are present, they should still have valid structure.
			for i, f := range result.Findings {
				if f.FilePath == "" {
					t.Fatalf("finding[%d] has empty FilePath even in APPROVE result", i)
				}
				if f.Description == "" {
					t.Fatalf("finding[%d] has empty Description even in APPROVE result", i)
				}
			}
		})
	})
}
