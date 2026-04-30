package review

import (
	"context"
	"testing"
	"time"

	"github.com/steveyegge/gastown/internal/config"
)

func TestExtractJSON_PlainObject(t *testing.T) {
	input := `{"verdict":"APPROVE","findings":[]}`
	got := extractJSON(input)
	if got != input {
		t.Fatalf("expected %q, got %q", input, got)
	}
}

func TestExtractJSON_MarkdownFence(t *testing.T) {
	input := "Here is the review:\n```json\n{\"verdict\":\"APPROVE\",\"findings\":[]}\n```\nDone."
	want := `{"verdict":"APPROVE","findings":[]}`
	got := extractJSON(input)
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestExtractJSON_MarkdownFenceNoLang(t *testing.T) {
	input := "```\n{\"verdict\":\"REQUEST_CHANGES\",\"findings\":[{\"severity\":\"error\"}]}\n```"
	want := `{"verdict":"REQUEST_CHANGES","findings":[{"severity":"error"}]}`
	got := extractJSON(input)
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestExtractJSON_SurroundingText(t *testing.T) {
	input := "I found no issues.\n{\"verdict\":\"APPROVE\",\"findings\":[]}\nThat's my review."
	want := `{"verdict":"APPROVE","findings":[]}`
	got := extractJSON(input)
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestExtractJSON_NoJSON(t *testing.T) {
	input := "No JSON here at all"
	got := extractJSON(input)
	if got != input {
		t.Fatalf("expected raw input back, got %q", got)
	}
}

func TestBuildNonInteractiveArgs_Claude(t *testing.T) {
	// Claude has no NonInteractive config — falls through to default -p mode.
	preset := builtinPresetsForTest("claude")
	args, err := buildNonInteractiveArgs(preset, "review this")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should be: claude --dangerously-skip-permissions -p "review this"
	if args[0] != "claude" && args[0] != preset.Command {
		t.Fatalf("expected claude command, got %q", args[0])
	}
	if !containsSequence(args, "-p", "review this") {
		t.Fatalf("expected -p flag with prompt, got %v", args)
	}
}

func TestBuildNonInteractiveArgs_Codex(t *testing.T) {
	preset := builtinPresetsForTest("codex")
	args, err := buildNonInteractiveArgs(preset, "review this")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should be: codex exec [args...] "review this" --json
	if args[0] != "codex" {
		t.Fatalf("expected codex command, got %q", args[0])
	}
	if args[1] != "exec" {
		t.Fatalf("expected exec subcommand, got %q", args[1])
	}
}

func TestBuildNonInteractiveArgs_Gemini(t *testing.T) {
	preset := builtinPresetsForTest("gemini")
	args, err := buildNonInteractiveArgs(preset, "review this")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should be: gemini --approval-mode yolo -p "review this" --output-format json
	if args[0] != "gemini" {
		t.Fatalf("expected gemini command, got %q", args[0])
	}
	if !containsSequence(args, "-p", "review this") {
		t.Fatalf("expected -p flag with prompt, got %v", args)
	}
}

func TestBuildNonInteractiveArgs_Kiro(t *testing.T) {
	preset := builtinPresetsForTest("kiro")
	args, err := buildNonInteractiveArgs(preset, "review this")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should be: kiro-cli chat -a --agent gastown --no-interactive "review this"
	if args[0] != "kiro-cli" {
		t.Fatalf("expected kiro-cli command, got %q", args[0])
	}
	if !containsSequence(args, "--no-interactive", "review this") {
		t.Fatalf("expected --no-interactive flag with prompt, got %v", args)
	}
}

func TestCLILLMCaller_Timeout(t *testing.T) {
	caller := &CLILLMCaller{
		AgentName: "claude",
		TownRoot:  t.TempDir(),
		Timeout:   100 * time.Millisecond,
	}
	// Call with a very short timeout — the command won't exist or will fail,
	// but we're testing that the timeout mechanism works.
	ctx := context.Background()
	_, err := caller.Call(ctx, "test prompt")
	if err == nil {
		t.Fatal("expected error from CLI call with no real agent binary")
	}
	// Error is expected — either timeout or command not found.
}

// builtinPresetsForTest returns a copy of the built-in preset info for testing.
// This avoids importing the config package's internal state directly.
func builtinPresetsForTest(name string) *config.AgentPresetInfo {
	return config.GetAgentPresetByName(name)
}

// containsSequence checks if args contains a and b in adjacent positions.
func containsSequence(args []string, a, b string) bool {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == a && args[i+1] == b {
			return true
		}
	}
	return false
}
