package envelope

import "fmt"

// ValidateRefineryDispatch checks the RefineryInput against its contract.
// If the rig at rigDir has no envelope config, validation is skipped (nil
// returned) for backward compatibility (Requirement 15.4). Returns an error
// describing all validation failures, or nil on success.
func ValidateRefineryDispatch(input RefineryInput, rigDir string) error {
	cfg := LoadRigEnvelopeConfig(rigDir)
	if cfg == nil {
		return nil // legacy mode — skip validation
	}

	errs := ValidateInput(input)
	if len(errs) == 0 {
		return nil
	}

	return fmt.Errorf("refinery input validation failed: %v", formatValidationErrors(errs))
}

// ValidateRefineryCompletion checks the RefineryOutput against its contract.
// If the rig at rigDir has no envelope config, validation is skipped (nil
// returned) for backward compatibility (Requirement 15.4). Returns an error
// describing all validation failures, or nil on success.
func ValidateRefineryCompletion(output RefineryOutput, rigDir string) error {
	cfg := LoadRigEnvelopeConfig(rigDir)
	if cfg == nil {
		return nil // legacy mode — skip validation
	}

	errs := ValidateOutput(output)
	if len(errs) == 0 {
		return nil
	}

	return fmt.Errorf("refinery output validation failed: %v", formatValidationErrors(errs))
}

// formatValidationErrors produces a human-readable summary of validation errors.
func formatValidationErrors(errs []ValidationError) string {
	if len(errs) == 0 {
		return ""
	}
	msg := ""
	for i, e := range errs {
		if i > 0 {
			msg += "; "
		}
		msg += e.Field + ": " + e.Message
	}
	return msg
}
