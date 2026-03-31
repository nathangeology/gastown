package envelope

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// ValidationError describes a single field validation failure.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidateInput validates a struct against its `validate` struct tags.
// Returns nil if all fields are valid, or a slice of validation errors.
func ValidateInput(v interface{}) []ValidationError {
	return validateStruct(v, "")
}

// ValidateOutput validates a struct against its `validate` struct tags.
// Returns nil if all fields are valid, or a slice of validation errors.
func ValidateOutput(v interface{}) []ValidationError {
	return validateStruct(v, "")
}

// validateStruct walks the exported fields of a struct, checking each
// field's `validate` tag directives. prefix is used for nested struct
// field names (e.g. "TestResults.PassCount").
func validateStruct(v interface{}, prefix string) []ValidationError {
	val := reflect.ValueOf(v)
	// Dereference pointer if needed.
	for val.Kind() == reflect.Ptr {
		if val.IsNil() {
			return nil
		}
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return nil
	}

	var errs []ValidationError
	t := val.Type()

	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		fv := val.Field(i)

		// Skip unexported fields.
		if !sf.IsExported() {
			continue
		}

		fieldName := sf.Name
		if prefix != "" {
			fieldName = prefix + "." + sf.Name
		}

		tag := sf.Tag.Get("validate")

		// Recurse into nested structs even without a validate tag.
		if fv.Kind() == reflect.Struct && sf.Type != reflect.TypeOf(struct{}{}) {
			nested := validateStruct(fv.Interface(), fieldName)
			errs = append(errs, nested...)
		}

		if tag == "" {
			continue
		}

		directives := strings.Split(tag, ",")
		for _, d := range directives {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			if err := checkDirective(d, fieldName, fv); err != nil {
				errs = append(errs, *err)
			}
		}
	}

	if len(errs) == 0 {
		return nil
	}
	return errs
}

// checkDirective evaluates a single validate directive against a field value.
func checkDirective(directive, fieldName string, fv reflect.Value) *ValidationError {
	switch {
	case directive == "required":
		return checkRequired(fieldName, fv)
	case strings.HasPrefix(directive, "oneof="):
		options := strings.TrimPrefix(directive, "oneof=")
		return checkOneOf(fieldName, fv, options)
	case strings.HasPrefix(directive, "min="):
		raw := strings.TrimPrefix(directive, "min=")
		n, err := strconv.Atoi(raw)
		if err != nil {
			return &ValidationError{Field: fieldName, Message: fmt.Sprintf("invalid min value: %s", raw)}
		}
		return checkMin(fieldName, fv, n)
	case strings.HasPrefix(directive, "max="):
		raw := strings.TrimPrefix(directive, "max=")
		n, err := strconv.Atoi(raw)
		if err != nil {
			return &ValidationError{Field: fieldName, Message: fmt.Sprintf("invalid max value: %s", raw)}
		}
		return checkMax(fieldName, fv, n)
	default:
		// Unknown directive — ignore silently for forward compatibility.
		return nil
	}
}

// checkRequired verifies the field is non-zero/non-empty.
func checkRequired(field string, fv reflect.Value) *ValidationError {
	switch fv.Kind() {
	case reflect.String:
		if fv.String() == "" {
			return &ValidationError{Field: field, Message: "required"}
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if fv.Int() == 0 {
			return &ValidationError{Field: field, Message: "required"}
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if fv.Uint() == 0 {
			return &ValidationError{Field: field, Message: "required"}
		}
	case reflect.Float32, reflect.Float64:
		if fv.Float() == 0 {
			return &ValidationError{Field: field, Message: "required"}
		}
	case reflect.Slice, reflect.Map:
		if fv.IsNil() || fv.Len() == 0 {
			return &ValidationError{Field: field, Message: "required"}
		}
	case reflect.Ptr, reflect.Interface:
		if fv.IsNil() {
			return &ValidationError{Field: field, Message: "required"}
		}
	case reflect.Bool:
		if !fv.Bool() {
			return &ValidationError{Field: field, Message: "required"}
		}
	default:
		if fv.IsZero() {
			return &ValidationError{Field: field, Message: "required"}
		}
	}
	return nil
}

// checkOneOf verifies a string field's value is one of the space-separated options.
func checkOneOf(field string, fv reflect.Value, options string) *ValidationError {
	if fv.Kind() != reflect.String {
		return &ValidationError{Field: field, Message: "oneof applies only to string fields"}
	}
	val := fv.String()
	allowed := strings.Fields(options)
	for _, a := range allowed {
		if val == a {
			return nil
		}
	}
	return &ValidationError{
		Field:   field,
		Message: fmt.Sprintf("must be one of [%s]", strings.Join(allowed, " ")),
	}
}

// checkMin verifies an integer field's value is >= n.
func checkMin(field string, fv reflect.Value, n int) *ValidationError {
	switch fv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if fv.Int() < int64(n) {
			return &ValidationError{Field: field, Message: fmt.Sprintf("must be >= %d", n)}
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if n >= 0 && fv.Uint() < uint64(n) {
			return &ValidationError{Field: field, Message: fmt.Sprintf("must be >= %d", n)}
		}
	default:
		return &ValidationError{Field: field, Message: "min applies only to integer fields"}
	}
	return nil
}

// checkMax verifies an integer field's value is <= n.
func checkMax(field string, fv reflect.Value, n int) *ValidationError {
	switch fv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if fv.Int() > int64(n) {
			return &ValidationError{Field: field, Message: fmt.Sprintf("must be <= %d", n)}
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if fv.Uint() > uint64(n) {
			return &ValidationError{Field: field, Message: fmt.Sprintf("must be <= %d", n)}
		}
	default:
		return &ValidationError{Field: field, Message: "max applies only to integer fields"}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Per-role I/O contract structs
// ---------------------------------------------------------------------------

// TestResults holds pass/fail/skip counts from a polecat's test run.
type TestResults struct {
	PassCount int `json:"pass_count" validate:"min=0"`
	FailCount int `json:"fail_count" validate:"min=0"`
	SkipCount int `json:"skip_count" validate:"min=0"`
}

// PolecatInput is the Input_Contract for the Polecat role.
type PolecatInput struct {
	BeadID      string `json:"bead_id"      validate:"required"`
	FormulaName string `json:"formula_name" validate:"required"`
	RigName     string `json:"rig_name"     validate:"required"`
}

// PolecatOutput is the Output_Contract for the Polecat role.
type PolecatOutput struct {
	Branch       string      `json:"branch"        validate:"required"`
	FilesChanged []string    `json:"files_changed"`
	TestResults  TestResults `json:"test_results"`
	Status       string      `json:"status"        validate:"required,oneof=COMPLETED ESCALATED DEFERRED"`
}

// RefineryInput is the Input_Contract for the Refinery role.
type RefineryInput struct {
	Branch  string `json:"branch"   validate:"required"`
	IssueID string `json:"issue_id" validate:"required"`
	Polecat string `json:"polecat"  validate:"required"`
	RigName string `json:"rig_name" validate:"required"`
}

// RefineryOutput is the Output_Contract for the Refinery role.
type RefineryOutput struct {
	MergeStatus string `json:"merge_status" validate:"required,oneof=MERGED FAILED CONFLICT"`
	MergeCommit string `json:"merge_commit,omitempty"`
	Error       string `json:"error,omitempty"`
}

// SecurityReviewerInput is the Input_Contract for the Security_Reviewer role.
type SecurityReviewerInput struct {
	Diff    string `json:"diff"     validate:"required"`
	Branch  string `json:"branch"   validate:"required"`
	IssueID string `json:"issue_id" validate:"required"`
	RigName string `json:"rig_name" validate:"required"`
}

// QualityReviewerInput is the Input_Contract for the Quality_Reviewer role.
type QualityReviewerInput struct {
	Diff    string `json:"diff"     validate:"required"`
	Branch  string `json:"branch"   validate:"required"`
	IssueID string `json:"issue_id" validate:"required"`
	RigName string `json:"rig_name" validate:"required"`
	Context string `json:"context"  validate:"required"`
}
