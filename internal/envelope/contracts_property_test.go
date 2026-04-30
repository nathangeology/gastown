package envelope

// Feature: agent-envelopes, Property 3: Input contract validation correctness

import (
	"testing"

	"pgregory.net/rapid"
)

// genNonEmptyString draws a non-empty alphanumeric string.
func genNonEmptyString(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-zA-Z0-9_-]{1,32}`).Draw(t, label)
}

// --- PolecatInput generators ---

func genValidPolecatInput(t *rapid.T) PolecatInput {
	return PolecatInput{
		BeadID:      genNonEmptyString(t, "beadID"),
		FormulaName: genNonEmptyString(t, "formulaName"),
		RigName:     genNonEmptyString(t, "rigName"),
	}
}

func genInvalidPolecatInput(t *rapid.T) PolecatInput {
	inp := genValidPolecatInput(t)
	// Randomly blank at least one required field.
	mask := rapid.IntRange(1, 7).Draw(t, "mask") // 3 bits, at least one set
	if mask&1 != 0 {
		inp.BeadID = ""
	}
	if mask&2 != 0 {
		inp.FormulaName = ""
	}
	if mask&4 != 0 {
		inp.RigName = ""
	}
	return inp
}

// --- RefineryInput generators ---

func genValidRefineryInput(t *rapid.T) RefineryInput {
	return RefineryInput{
		Branch:  genNonEmptyString(t, "branch"),
		IssueID: genNonEmptyString(t, "issueID"),
		Polecat: genNonEmptyString(t, "polecat"),
		RigName: genNonEmptyString(t, "rigName"),
	}
}

func genInvalidRefineryInput(t *rapid.T) RefineryInput {
	inp := genValidRefineryInput(t)
	mask := rapid.IntRange(1, 15).Draw(t, "mask") // 4 bits, at least one set
	if mask&1 != 0 {
		inp.Branch = ""
	}
	if mask&2 != 0 {
		inp.IssueID = ""
	}
	if mask&4 != 0 {
		inp.Polecat = ""
	}
	if mask&8 != 0 {
		inp.RigName = ""
	}
	return inp
}

// --- SecurityReviewerInput generators ---

func genValidSecurityReviewerInput(t *rapid.T) SecurityReviewerInput {
	return SecurityReviewerInput{
		Diff:    genNonEmptyString(t, "diff"),
		Branch:  genNonEmptyString(t, "branch"),
		IssueID: genNonEmptyString(t, "issueID"),
		RigName: genNonEmptyString(t, "rigName"),
	}
}

func genInvalidSecurityReviewerInput(t *rapid.T) SecurityReviewerInput {
	inp := genValidSecurityReviewerInput(t)
	mask := rapid.IntRange(1, 15).Draw(t, "mask") // 4 bits, at least one set
	if mask&1 != 0 {
		inp.Diff = ""
	}
	if mask&2 != 0 {
		inp.Branch = ""
	}
	if mask&4 != 0 {
		inp.IssueID = ""
	}
	if mask&8 != 0 {
		inp.RigName = ""
	}
	return inp
}

// --- QualityReviewerInput generators ---

func genValidQualityReviewerInput(t *rapid.T) QualityReviewerInput {
	return QualityReviewerInput{
		Diff:    genNonEmptyString(t, "diff"),
		Branch:  genNonEmptyString(t, "branch"),
		IssueID: genNonEmptyString(t, "issueID"),
		RigName: genNonEmptyString(t, "rigName"),
		Context: genNonEmptyString(t, "context"),
	}
}

func genInvalidQualityReviewerInput(t *rapid.T) QualityReviewerInput {
	inp := genValidQualityReviewerInput(t)
	mask := rapid.IntRange(1, 31).Draw(t, "mask") // 5 bits, at least one set
	if mask&1 != 0 {
		inp.Diff = ""
	}
	if mask&2 != 0 {
		inp.Branch = ""
	}
	if mask&4 != 0 {
		inp.IssueID = ""
	}
	if mask&8 != 0 {
		inp.RigName = ""
	}
	if mask&16 != 0 {
		inp.Context = ""
	}
	return inp
}

// countEmptyFields counts how many of the given strings are empty.
func countEmptyFields(fields ...string) int {
	n := 0
	for _, f := range fields {
		if f == "" {
			n++
		}
	}
	return n
}

// **Validates: Requirements 1.3, 1.4, 3.1, 6.1, 8.2, 9.2**
// Property 3: Input contract validation correctness
// Generate random contract structs with valid/invalid fields, verify
// ValidateInput returns no errors for valid inputs and at least one error
// for invalid inputs.
func TestPropertyInputContractValidation(t *testing.T) {
	t.Run("PolecatInput_valid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			inp := genValidPolecatInput(t)
			errs := ValidateInput(inp)
			if errs != nil {
				t.Fatalf("ValidateInput returned errors for valid PolecatInput: %v", errs)
			}
		})
	})

	t.Run("PolecatInput_invalid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			inp := genInvalidPolecatInput(t)
			errs := ValidateInput(inp)
			if len(errs) == 0 {
				t.Fatalf("ValidateInput returned no errors for invalid PolecatInput: %+v", inp)
			}
			empty := countEmptyFields(inp.BeadID, inp.FormulaName, inp.RigName)
			if len(errs) < empty {
				t.Fatalf("expected at least %d errors (empty fields), got %d", empty, len(errs))
			}
		})
	})

	t.Run("RefineryInput_valid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			inp := genValidRefineryInput(t)
			errs := ValidateInput(inp)
			if errs != nil {
				t.Fatalf("ValidateInput returned errors for valid RefineryInput: %v", errs)
			}
		})
	})

	t.Run("RefineryInput_invalid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			inp := genInvalidRefineryInput(t)
			errs := ValidateInput(inp)
			if len(errs) == 0 {
				t.Fatalf("ValidateInput returned no errors for invalid RefineryInput: %+v", inp)
			}
			empty := countEmptyFields(inp.Branch, inp.IssueID, inp.Polecat, inp.RigName)
			if len(errs) < empty {
				t.Fatalf("expected at least %d errors (empty fields), got %d", empty, len(errs))
			}
		})
	})

	t.Run("SecurityReviewerInput_valid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			inp := genValidSecurityReviewerInput(t)
			errs := ValidateInput(inp)
			if errs != nil {
				t.Fatalf("ValidateInput returned errors for valid SecurityReviewerInput: %v", errs)
			}
		})
	})

	t.Run("SecurityReviewerInput_invalid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			inp := genInvalidSecurityReviewerInput(t)
			errs := ValidateInput(inp)
			if len(errs) == 0 {
				t.Fatalf("ValidateInput returned no errors for invalid SecurityReviewerInput: %+v", inp)
			}
			empty := countEmptyFields(inp.Diff, inp.Branch, inp.IssueID, inp.RigName)
			if len(errs) < empty {
				t.Fatalf("expected at least %d errors (empty fields), got %d", empty, len(errs))
			}
		})
	})

	t.Run("QualityReviewerInput_valid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			inp := genValidQualityReviewerInput(t)
			errs := ValidateInput(inp)
			if errs != nil {
				t.Fatalf("ValidateInput returned errors for valid QualityReviewerInput: %v", errs)
			}
		})
	})

	t.Run("QualityReviewerInput_invalid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			inp := genInvalidQualityReviewerInput(t)
			errs := ValidateInput(inp)
			if len(errs) == 0 {
				t.Fatalf("ValidateInput returned no errors for invalid QualityReviewerInput: %+v", inp)
			}
			empty := countEmptyFields(inp.Diff, inp.Branch, inp.IssueID, inp.RigName, inp.Context)
			if len(errs) < empty {
				t.Fatalf("expected at least %d errors (empty fields), got %d", empty, len(errs))
			}
		})
	})
}

// Feature: agent-envelopes, Property 4: Output contract validation correctness

// --- PolecatOutput generators ---

func genValidPolecatOutput(t *rapid.T) PolecatOutput {
	statuses := []string{"COMPLETED", "ESCALATED", "DEFERRED"}
	statusIdx := rapid.IntRange(0, len(statuses)-1).Draw(t, "statusIdx")

	nFiles := rapid.IntRange(0, 5).Draw(t, "nFiles")
	files := make([]string, nFiles)
	for i := range files {
		files[i] = genNonEmptyString(t, "file")
	}

	return PolecatOutput{
		Branch:       genNonEmptyString(t, "branch"),
		FilesChanged: files,
		TestResults: TestResults{
			PassCount: rapid.IntRange(0, 1000).Draw(t, "passCount"),
			FailCount: rapid.IntRange(0, 1000).Draw(t, "failCount"),
			SkipCount: rapid.IntRange(0, 1000).Draw(t, "skipCount"),
		},
		Status: statuses[statusIdx],
	}
}

func genInvalidPolecatOutput(t *rapid.T) PolecatOutput {
	// Start with a valid output, then introduce at least one defect.
	out := genValidPolecatOutput(t)

	// Defect categories (bit mask):
	//   1 = empty Branch (required)
	//   2 = invalid Status (oneof violation)
	//   4 = negative PassCount (min=0 violation)
	//   8 = negative FailCount (min=0 violation)
	//  16 = negative SkipCount (min=0 violation)
	mask := rapid.IntRange(1, 31).Draw(t, "mask") // at least one defect

	if mask&1 != 0 {
		out.Branch = ""
	}
	if mask&2 != 0 {
		out.Status = "INVALID_STATUS"
	}
	if mask&4 != 0 {
		out.TestResults.PassCount = -rapid.IntRange(1, 100).Draw(t, "negPass")
	}
	if mask&8 != 0 {
		out.TestResults.FailCount = -rapid.IntRange(1, 100).Draw(t, "negFail")
	}
	if mask&16 != 0 {
		out.TestResults.SkipCount = -rapid.IntRange(1, 100).Draw(t, "negSkip")
	}
	return out
}

// --- RefineryOutput generators ---

func genValidRefineryOutput(t *rapid.T) RefineryOutput {
	statuses := []string{"MERGED", "FAILED", "CONFLICT"}
	statusIdx := rapid.IntRange(0, len(statuses)-1).Draw(t, "statusIdx")

	return RefineryOutput{
		MergeStatus: statuses[statusIdx],
		MergeCommit: rapid.StringMatching(`[a-f0-9]{0,40}`).Draw(t, "mergeCommit"),
		Error:       rapid.StringMatching(`[a-zA-Z0-9 ]{0,64}`).Draw(t, "error"),
	}
}

func genInvalidRefineryOutput(t *rapid.T) RefineryOutput {
	out := genValidRefineryOutput(t)

	// Defect categories (bit mask):
	//   1 = empty MergeStatus (required)
	//   2 = invalid MergeStatus (oneof violation)
	mask := rapid.IntRange(1, 3).Draw(t, "mask")

	if mask&1 != 0 {
		out.MergeStatus = ""
	} else if mask&2 != 0 {
		out.MergeStatus = "INVALID_MERGE"
	}
	return out
}

// **Validates: Requirements 1.5, 1.6, 3.2, 3.4, 6.2**
// Property 4: Output contract validation correctness
// Generate random output structs with valid/invalid fields, verify
// ValidateOutput returns no errors for valid outputs and at least one error
// for invalid outputs.
func TestPropertyOutputContractValidation(t *testing.T) {
	t.Run("PolecatOutput_valid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			out := genValidPolecatOutput(t)
			errs := ValidateOutput(out)
			if errs != nil {
				t.Fatalf("ValidateOutput returned errors for valid PolecatOutput: %v", errs)
			}
		})
	})

	t.Run("PolecatOutput_invalid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			out := genInvalidPolecatOutput(t)
			errs := ValidateOutput(out)
			if len(errs) == 0 {
				t.Fatalf("ValidateOutput returned no errors for invalid PolecatOutput: %+v", out)
			}
		})
	})

	t.Run("PolecatOutput_negative_test_results", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			out := genValidPolecatOutput(t)
			// Force at least one negative count to violate min=0.
			field := rapid.IntRange(0, 2).Draw(t, "field")
			neg := -rapid.IntRange(1, 100).Draw(t, "negVal")
			switch field {
			case 0:
				out.TestResults.PassCount = neg
			case 1:
				out.TestResults.FailCount = neg
			case 2:
				out.TestResults.SkipCount = neg
			}
			errs := ValidateOutput(out)
			if len(errs) == 0 {
				t.Fatalf("ValidateOutput returned no errors for PolecatOutput with negative TestResults: %+v", out)
			}
		})
	})

	t.Run("RefineryOutput_valid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			out := genValidRefineryOutput(t)
			errs := ValidateOutput(out)
			if errs != nil {
				t.Fatalf("ValidateOutput returned errors for valid RefineryOutput: %v", errs)
			}
		})
	})

	t.Run("RefineryOutput_invalid", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			out := genInvalidRefineryOutput(t)
			errs := ValidateOutput(out)
			if len(errs) == 0 {
				t.Fatalf("ValidateOutput returned no errors for invalid RefineryOutput: %+v", out)
			}
		})
	})
}
