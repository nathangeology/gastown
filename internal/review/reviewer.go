package review

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/steveyegge/gastown/internal/envelope"
)

// LLMCaller abstracts the LLM API call for testability.
type LLMCaller interface {
	Call(ctx context.Context, prompt string) (string, error)
}

// LLMReviewerStage wraps an LLM call inside an envelope for budget/timeout.
type LLMReviewerStage struct {
	RoleName    string
	EnvelopeDef *envelope.EnvelopeDef
	BuildPrompt func(StageInput) string
	LLM         LLMCaller
}

// Name returns the stage name.
func (s *LLMReviewerStage) Name() string { return s.RoleName }

// Run executes the LLM reviewer within an envelope lifecycle.
//
// Steps:
//  1. Create a new envelope from the EnvelopeDef
//  2. Transition through INITIALIZING → VALIDATING_INPUT → DISPATCHED → RUNNING
//  3. Call the LLM with the built prompt
//  4. Parse the JSON response into a ReviewResult
//  5. Transition RUNNING → VALIDATING_OUTPUT → COMPLETED
//  6. Return the ReviewResult
func (s *LLMReviewerStage) Run(ctx context.Context, input StageInput) (*ReviewResult, error) {
	start := time.Now()

	// 1. Create envelope instance from the definition.
	env := &envelope.Envelope{
		ID:          fmt.Sprintf("env-%s", uuid.New().String()),
		Role:        s.EnvelopeDef.Role,
		State:       envelope.StateInitializing,
		Budget:      s.EnvelopeDef.Budget,
		RetryPolicy: s.EnvelopeDef.RetryPolicy,
	}

	// 2. Transition: INITIALIZING → VALIDATING_INPUT → DISPATCHED → RUNNING
	for _, next := range []envelope.State{
		envelope.StateValidatingInput,
		envelope.StateDispatched,
		envelope.StateRunning,
	} {
		if err := env.Transition(next); err != nil {
			return nil, fmt.Errorf("%s: envelope transition to %s: %w", s.RoleName, next, err)
		}
	}

	// 3. Build prompt and call LLM.
	prompt := s.BuildPrompt(input)
	response, err := s.LLM.Call(ctx, prompt)
	if err != nil {
		// On LLM error, transition to TIMED_OUT (budget/timeout exceeded).
		_ = env.Transition(envelope.StateTimedOut)
		return nil, fmt.Errorf("%s: LLM call failed: %w", s.RoleName, err)
	}

	// 4. Parse structured JSON response into ReviewResult.
	result, err := parseLLMResponse(response, s.RoleName, start)
	if err != nil {
		_ = env.Transition(envelope.StateTimedOut)
		return nil, fmt.Errorf("%s: failed to parse LLM response: %w", s.RoleName, err)
	}

	// 5. Transition: RUNNING → VALIDATING_OUTPUT → COMPLETED
	for _, next := range []envelope.State{
		envelope.StateValidatingOutput,
		envelope.StateCompleted,
	} {
		if err := env.Transition(next); err != nil {
			return nil, fmt.Errorf("%s: envelope transition to %s: %w", s.RoleName, next, err)
		}
	}

	// 6. Return the ReviewResult.
	return result, nil
}

// llmResponse is the expected JSON structure from the LLM.
type llmResponse struct {
	Verdict  string    `json:"verdict"`
	Findings []Finding `json:"findings"`
	Feedback string    `json:"feedback,omitempty"`
}

// parseLLMResponse parses the LLM JSON output into a ReviewResult.
func parseLLMResponse(raw, stageName string, start time.Time) (*ReviewResult, error) {
	var resp llmResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	verdict := Verdict(resp.Verdict)
	if verdict != VerdictApprove && verdict != VerdictRequestChanges {
		return nil, fmt.Errorf("unknown verdict %q", resp.Verdict)
	}

	return &ReviewResult{
		StageName: stageName,
		Verdict:   verdict,
		Findings:  resp.Findings,
		Feedback:  resp.Feedback,
		Duration:  time.Since(start),
		Timestamp: time.Now(),
	}, nil
}

// ---------------------------------------------------------------------------
// Security Reviewer
// ---------------------------------------------------------------------------

const securityPromptTemplate = `You are a security reviewer. Analyze the following code diff for security issues.

Check for:
- Hardcoded secrets (API keys, passwords, tokens, private keys)
- SQL injection patterns (unsanitized user input in queries)
- Command injection patterns (unsanitized input in exec/system calls)
- Path traversal vulnerabilities (unsanitized file paths)
- Insecure cryptographic usage (weak algorithms, hardcoded IVs)
- Dependency vulnerabilities (known vulnerable imports)

Branch: %s
Issue: %s
Rig: %s

Diff:
%s

Respond with a JSON object:
{
  "verdict": "APPROVE" or "REQUEST_CHANGES",
  "findings": [
    {
      "severity": "error" | "warning" | "info",
      "category": "<category>",
      "file_path": "<file>",
      "line_start": <line>,
      "description": "<description>"
    }
  ],
  "feedback": "<optional summary>"
}

If no issues are found, respond with verdict "APPROVE" and an empty findings array.`

func buildSecurityPrompt(input StageInput) string {
	return fmt.Sprintf(securityPromptTemplate, input.Branch, input.IssueID, input.RigName, input.Diff)
}

// NewSecurityReviewer creates a security reviewer stage with the given LLM caller.
func NewSecurityReviewer(llm LLMCaller) *LLMReviewerStage {
	return &LLMReviewerStage{
		RoleName: envelope.RoleSecurityReviewer,
		EnvelopeDef: &envelope.EnvelopeDef{
			Role:        envelope.RoleSecurityReviewer,
			Budget:      envelope.Budget{MaxTokens: 50_000, MaxWallTime: 10 * time.Minute},
			RetryPolicy: envelope.RetryPolicy{MaxRetries: 1},
		},
		BuildPrompt: buildSecurityPrompt,
		LLM:         llm,
	}
}

// ---------------------------------------------------------------------------
// Quality Reviewer
// ---------------------------------------------------------------------------

const qualityPromptTemplate = `You are a code quality reviewer. Analyze the following code diff for quality issues.

Check for:
- Naming conventions (unclear, inconsistent, or misleading names)
- Error handling (missing error checks, swallowed errors, generic catches)
- Test coverage gaps (new code paths without corresponding tests)
- Unnecessary complexity (deeply nested logic, overly long functions)
- API contract violations (breaking changes, missing validation)
- Documentation gaps (exported symbols without docs, missing package docs)

Branch: %s
Issue: %s
Rig: %s

Context (existing code/docs):
%s

Diff:
%s

Respond with a JSON object:
{
  "verdict": "APPROVE" or "REQUEST_CHANGES",
  "findings": [
    {
      "severity": "error" | "warning" | "info",
      "category": "<category>",
      "file_path": "<file>",
      "line_start": <line>,
      "description": "<description>"
    }
  ],
  "feedback": "<optional summary>"
}

If no issues are found, respond with verdict "APPROVE" and an empty findings array.`

func buildQualityPrompt(input StageInput) string {
	return fmt.Sprintf(qualityPromptTemplate, input.Branch, input.IssueID, input.RigName, input.Context, input.Diff)
}

// NewQualityReviewer creates a quality reviewer stage with the given LLM caller.
func NewQualityReviewer(llm LLMCaller) *LLMReviewerStage {
	return &LLMReviewerStage{
		RoleName: envelope.RoleQualityReviewer,
		EnvelopeDef: &envelope.EnvelopeDef{
			Role:        envelope.RoleQualityReviewer,
			Budget:      envelope.Budget{MaxTokens: 50_000, MaxWallTime: 10 * time.Minute},
			RetryPolicy: envelope.RetryPolicy{MaxRetries: 1},
		},
		BuildPrompt: buildQualityPrompt,
		LLM:         llm,
	}
}

// ---------------------------------------------------------------------------
// Stub LLM Caller (for testing)
// ---------------------------------------------------------------------------

// StubLLMCaller is a test double that returns a default APPROVE result.
type StubLLMCaller struct{}

// Call returns a JSON string representing an APPROVE ReviewResult with no findings.
func (s *StubLLMCaller) Call(_ context.Context, _ string) (string, error) {
	resp := llmResponse{
		Verdict:  string(VerdictApprove),
		Findings: []Finding{},
		Feedback: "",
	}
	b, _ := json.Marshal(resp)
	return string(b), nil
}
