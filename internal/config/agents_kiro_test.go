package config

import (
	"testing"
)

func TestKiroPresetExists(t *testing.T) {
	preset := GetAgentPreset(AgentKiro)
	if preset == nil {
		t.Fatal("Kiro preset not found")
	}

	if preset.Command != "kiro-cli" {
		t.Errorf("expected command 'kiro-cli', got '%s'", preset.Command)
	}

	if len(preset.Args) < 2 || preset.Args[0] != "chat" || preset.Args[1] != "-a" {
		t.Errorf("expected args ['chat', '-a'], got %v", preset.Args)
	}

	if preset.ConfigDir != ".kiro" {
		t.Errorf("expected config dir '.kiro', got '%s'", preset.ConfigDir)
	}

	if preset.HooksProvider != "kiro" {
		t.Errorf("expected hooks provider 'kiro', got '%s'", preset.HooksProvider)
	}

	if preset.HooksInformational {
		t.Error("expected HooksInformational to be false (kiro agent config hooks are executable)")
	}

	// Resume support: --resume resumes most recent (like Claude's --continue)
	if preset.ContinueFlag != "--resume" {
		t.Errorf("expected ContinueFlag '--resume', got '%s'", preset.ContinueFlag)
	}

	if preset.ResumeStyle != "flag" {
		t.Errorf("expected ResumeStyle 'flag', got '%s'", preset.ResumeStyle)
	}

	// NonInteractive config
	if preset.NonInteractive == nil {
		t.Fatal("expected NonInteractive config to be set")
	}
	if preset.NonInteractive.PromptFlag != "--no-interactive" {
		t.Errorf("expected NonInteractive.PromptFlag '--no-interactive', got '%s'", preset.NonInteractive.PromptFlag)
	}

	// ProcessNames should not include shells
	for _, name := range preset.ProcessNames {
		if name == "zsh" || name == "bash" || name == "sh" {
			t.Errorf("ProcessNames should not include shell '%s'", name)
		}
	}
}

func TestKiroInAgentList(t *testing.T) {
	agents := ListAgentPresets()

	found := false
	for _, name := range agents {
		if name == "kiro" {
			found = true
			break
		}
	}

	if !found {
		t.Error("kiro not found in agent preset list")
	}
}

func TestKiroRuntimeConfig(t *testing.T) {
	rc := RuntimeConfigFromPreset(AgentKiro)
	if rc == nil {
		t.Fatal("RuntimeConfigFromPreset returned nil")
	}

	if rc.Command != "kiro-cli" {
		t.Errorf("expected command 'kiro-cli', got '%s'", rc.Command)
	}

	if rc.Provider != "kiro" {
		t.Errorf("expected provider 'kiro', got '%s'", rc.Provider)
	}
}
