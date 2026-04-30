package review

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Stage is the interface every review stage implements.
type Stage interface {
	Name() string
	Run(ctx context.Context, input StageInput) (*ReviewResult, error)
}

// StageInput contains the data each stage needs.
type StageInput struct {
	Diff    string // unified diff
	Branch  string
	IssueID string
	RigName string
	Context string // relevant code/docs for quality reviewer
	WorkDir string // rig working directory
}

// defaultStaticTimeout is the default timeout for static analysis.
const defaultStaticTimeout = 5 * time.Minute

// StaticAnalysisStage runs lint, test, and typecheck commands.
type StaticAnalysisStage struct {
	LintCmd      string        // e.g., "golangci-lint run"
	TestCmd      string        // e.g., "go test ./..."
	TypeCheckCmd string        // e.g., "go vet ./..."
	Timeout      time.Duration // default 5 min
}

// Name returns the stage name.
func (s *StaticAnalysisStage) Name() string { return "static_analysis" }

// Run executes lint, test, and typecheck commands in the polecat worktree.
// Returns APPROVE if all pass, REQUEST_CHANGES with findings if any fail.
func (s *StaticAnalysisStage) Run(ctx context.Context, input StageInput) (*ReviewResult, error) {
	start := time.Now()

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultStaticTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type check struct {
		name string
		cmd  string
	}

	checks := []check{
		{"lint", s.LintCmd},
		{"test", s.TestCmd},
		{"typecheck", s.TypeCheckCmd},
	}

	var findings []Finding

	for _, c := range checks {
		if c.cmd == "" {
			continue
		}

		output, err := runCommand(ctx, c.cmd, input.WorkDir)
		if err != nil {
			// Check if the context deadline was exceeded (timeout).
			if ctx.Err() == context.DeadlineExceeded {
				findings = append(findings, Finding{
					Severity:    "error",
					Category:    c.name,
					FilePath:    "",
					Description: fmt.Sprintf("%s timed out after %s", c.name, timeout),
				})
				return &ReviewResult{
					StageName: "static_analysis",
					Verdict:   VerdictRequestChanges,
					Findings:  findings,
					Feedback:  fmt.Sprintf("Static analysis timed out during %s", c.name),
					Duration:  time.Since(start),
					Timestamp: time.Now(),
				}, nil
			}

			// Command failed — capture output as a finding.
			desc := strings.TrimSpace(output)
			if desc == "" {
				desc = err.Error()
			}
			findings = append(findings, Finding{
				Severity:    "error",
				Category:    c.name,
				FilePath:    "",
				Description: desc,
			})
		}
	}

	if len(findings) > 0 {
		return &ReviewResult{
			StageName: "static_analysis",
			Verdict:   VerdictRequestChanges,
			Findings:  findings,
			Feedback:  "Static analysis found issues",
			Duration:  time.Since(start),
			Timestamp: time.Now(),
		}, nil
	}

	return &ReviewResult{
		StageName: "static_analysis",
		Verdict:   VerdictApprove,
		Findings:  []Finding{},
		Duration:  time.Since(start),
		Timestamp: time.Now(),
	}, nil
}

// runCommand executes a shell command string in the given directory,
// returning combined stdout+stderr output and any error.
func runCommand(ctx context.Context, cmdStr, dir string) (string, error) {
	parts := strings.Fields(cmdStr)
	if len(parts) == 0 {
		return "", fmt.Errorf("empty command")
	}

	cmd := exec.CommandContext(ctx, parts[0], parts[1:]...)
	cmd.Dir = dir

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	err := cmd.Run()
	return buf.String(), err
}
