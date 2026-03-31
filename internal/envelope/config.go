package envelope

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// RigEnvelopeConfig is the per-rig envelope configuration stored under the
// "envelopes" key in a rig's config.json. Rigs without this key operate in
// legacy mode (Requirement 15.4).
type RigEnvelopeConfig struct {
	Enabled         bool                       `json:"enabled"`
	BudgetOverrides map[string]json.RawMessage `json:"budget_overrides,omitempty"`
}

// LoadRigEnvelopeConfig reads the rig's config.json and extracts the
// "envelopes" section. Returns nil if the file does not exist, cannot be
// parsed, or does not contain an "envelopes" key. This makes rigs without
// envelope config backward-compatible — they simply skip envelope logic.
func LoadRigEnvelopeConfig(rigDir string) *RigEnvelopeConfig {
	configPath := filepath.Join(rigDir, "config.json")
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil
	}

	var raw struct {
		Envelopes json.RawMessage `json:"envelopes"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	if raw.Envelopes == nil {
		return nil
	}

	var cfg RigEnvelopeConfig
	if err := json.Unmarshal(raw.Envelopes, &cfg); err != nil {
		return nil
	}
	if !cfg.Enabled {
		return nil
	}
	return &cfg
}
