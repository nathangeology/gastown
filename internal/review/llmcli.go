// Package review provides a configurable multi-stage review pipeline.
package review

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/steveyegge/gastown/internal/config"
)

// CLILLMCaller invokes an LLM agent CLI in non-interactive mode to get a
// single-shot response. It uses gastown's agent preset system so it works
// with any configured provider (kiro-cli, claude, codex, gemini, etc.).
//
// The caller resolves the agent command from the town/rig config hierarchy
// using the same resolution logic as session startup. This means swapping
// the town's default_agent or setting role_agents for security_reviewer /
// quality_reviewer automatically changes which CLI the reviewer uses.
type CLILLMCaller struct {
	// AgentName is the resolved agent name (e.g., "kiro", "claude", "codex").
	// If empty, the town's default agent is used.
	AgentName string

	// TownRoot is the Gas Town workspace root (e.g., ~/gt).
	TownRoot string

	// RigPath is the rig directory path for config resolution.
	// Empty for town-level resolution.
	RigPath string

	// Timeout is the maximum wall time for a single LLM call.
	// Default: 5 minutes.
	Timeout time.Duration

	// WorkDir is the working directory for the CLI process.
	// Defaults to TownRoot if empty.
	WorkDir string
}

// DefaultCLITimeout is the default timeout for CLI LLM calls.
const DefaultCLITimeout = 5 * time.Minute

// NewCLILLMCaller creates a CLILLMCaller that resolves the agent from
// the town/rig config. Pass empty agentName to use the default agent.
func NewCLILLMCaller(townRoot, rigPath, agentName string) *CLILLMCaller {
	return &CLILLMCaller{
		AgentName: agentName,
		TownRoot:  townRoot,
		RigPath:   rigPath,
		Timeout:   DefaultCLITimeout,
	}
}

// Call invokes the LLM CLI with the given prompt and returns the raw output.
// The prompt is passed via the agent's non-interactive mechanism:
//   - Agents with a Subcommand (codex): <cmd> <subcommand> "<prompt>"
//   - Agents with a PromptFlag (gemini, kiro): <cmd> <args> <flag> "<prompt>"
//   - Agents with neither (claude): <cmd> <args> -p "<prompt>"
//
// The response is expected to contain JSON (the review prompt instructs the
// LLM to respond with a JSON object). The caller extracts the JSON from the
// output, handling cases where the LLM wraps it in markdown fences.
func (c *CLILLMCaller) Call(ctx context.Context, prompt string) (string, error) {
	cmdArgs, err := c.buildCommand(prompt)
	if err != nil {
		return "", fmt.Errorf("build command: %w", err)
	}

	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultCLITimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	workDir := c.WorkDir
	if workDir == "" {
		workDir = c.TownRoot
	}
	cmd.Dir = workDir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("LLM CLI timed out after %s", timeout)
		}
		return "", fmt.Errorf("LLM CLI failed: %w (stderr: %s)", err, stderr.String())
	}

	raw := stdout.String()
	return extractJSON(raw), nil
}

// buildCommand constructs the CLI argv for a non-interactive LLM call.
// It resolves the agent preset and builds the appropriate command line
// based on the agent's non-interactive configuration.
func (c *CLILLMCaller) buildCommand(prompt string) ([]string, error) {
	// Resolve the agent preset. If AgentName is set, look it up directly.
	// Otherwise, resolve from town/rig config (same as session startup).
	var preset *config.AgentPresetInfo
	if c.AgentName != "" {
		preset = config.GetAgentPresetByName(c.AgentName)
	}
	if preset == nil {
		// Fall back to resolving from config hierarchy.
		rc := config.ResolveAgentConfig(c.TownRoot, c.RigPath)
		if rc != nil && rc.ResolvedAgent != "" {
			preset = config.GetAgentPresetByName(rc.ResolvedAgent)
		}
		// If still nil, try the command as a preset name.
		if preset == nil && rc != nil && rc.Command != "" {
			preset = config.GetAgentPresetByName(rc.Command)
		}
	}

	if preset == nil {
		return nil, fmt.Errorf("no agent preset found for %q", c.AgentName)
	}

	return buildNonInteractiveArgs(preset, prompt)
}

// buildNonInteractiveArgs constructs the CLI arguments for a non-interactive
// LLM call based on the agent's preset configuration.
//
// The three patterns across supported agents:
//
//  1. Subcommand mode (codex): codex exec -p "<prompt>" --json
//  2. PromptFlag mode (gemini, kiro): gemini -p "<prompt>" --output-format json
//  3. Default mode (claude): claude -p "<prompt>" --output-format json
//
// All agents get their standard Args (autonomous mode flags) plus the
// non-interactive flags. The prompt is always shell-safe (passed as a
// single argv element, not through a shell).
func buildNonInteractiveArgs(preset *config.AgentPresetInfo, prompt string) ([]string, error) {
	ni := preset.NonInteractive

	var args []string

	if ni != nil && ni.Subcommand != "" {
		// Subcommand mode: <cmd> <subcommand> [args...] <prompt-flag> "<prompt>"
		args = append(args, preset.Command, ni.Subcommand)
		// Add autonomous-mode args after subcommand.
		args = append(args, preset.Args...)
		if ni.PromptFlag != "" {
			args = append(args, ni.PromptFlag, prompt)
		} else {
			args = append(args, prompt)
		}
		if ni.OutputFlag != "" {
			args = append(args, strings.Fields(ni.OutputFlag)...)
		}
	} else if ni != nil && ni.PromptFlag != "" {
		// PromptFlag mode: <cmd> [args...] <prompt-flag> "<prompt>"
		args = append(args, preset.Command)
		args = append(args, preset.Args...)
		args = append(args, ni.PromptFlag, prompt)
		if ni.OutputFlag != "" {
			args = append(args, strings.Fields(ni.OutputFlag)...)
		}
	} else {
		// Default mode (claude-style): <cmd> [args...] -p "<prompt>"
		args = append(args, preset.Command)
		args = append(args, preset.Args...)
		args = append(args, "-p", prompt)
	}

	return args, nil
}

// extractJSON finds and returns the first JSON object in the output.
// LLMs often wrap JSON in markdown code fences (```json ... ```), so
// this strips those. If no JSON object is found, returns the raw string
// (parseLLMResponse will handle the error).
func extractJSON(raw string) string {
	raw = strings.TrimSpace(raw)

	// Strip markdown code fences if present.
	if idx := strings.Index(raw, "```json"); idx >= 0 {
		raw = raw[idx+7:]
		if end := strings.Index(raw, "```"); end >= 0 {
			raw = raw[:end]
		}
		return strings.TrimSpace(raw)
	}
	if idx := strings.Index(raw, "```"); idx >= 0 {
		raw = raw[idx+3:]
		if end := strings.Index(raw, "```"); end >= 0 {
			raw = raw[:end]
		}
		return strings.TrimSpace(raw)
	}

	// Find the first { and last } to extract the JSON object.
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start >= 0 && end > start {
		return raw[start : end+1]
	}

	return raw
}
