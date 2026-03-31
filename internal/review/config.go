package review

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// PipelineConfig controls which review pipeline stages are enabled per rig.
type PipelineConfig struct {
	Enabled       bool     `json:"enabled"`
	Stages        []string `json:"stages"`
	MaxCycles     int      `json:"max_cycles"`
	LintCmd       string   `json:"lint_cmd"`
	TestCmd       string   `json:"test_cmd"`
	TypeCheckCmd  string   `json:"typecheck_cmd"`
	StaticTimeout string   `json:"static_timeout"` // e.g. "5m"; default "5m"
}

// LoadConfig reads the rig's config.json and extracts the review_pipeline
// section. Returns nil if the file does not exist, cannot be parsed, or
// does not contain a review_pipeline key. This makes rigs without pipeline
// config backward-compatible — they simply skip the pipeline.
func LoadConfig(workDir, rigName string) *PipelineConfig {
	configPath := filepath.Join(workDir, "config.json")
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil
	}

	// Parse the top-level JSON to extract the review_pipeline key.
	var raw struct {
		ReviewPipeline json.RawMessage `json:"review_pipeline"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}

	if raw.ReviewPipeline == nil {
		return nil
	}

	var cfg PipelineConfig
	if err := json.Unmarshal(raw.ReviewPipeline, &cfg); err != nil {
		return nil
	}

	return &cfg
}
