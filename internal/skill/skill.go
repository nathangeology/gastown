// Package skill provides three-tier skill resolution and execution.
//
// Skills are executable files discovered from:
//
//	Tier 1: <rig>/skills/     (rig-specific)
//	Tier 2: <town>/skills/    (town-wide)
//	Tier 3: embedded system   (factory defaults)
//
// First match wins. Skills have optional TOML metadata in comment headers.
package skill

import (
	"bufio"
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed skills/*
var systemSkillsFS embed.FS

// Tier identifies where a skill was found.
type Tier string

const (
	TierRig    Tier = "rig"
	TierTown   Tier = "town"
	TierSystem Tier = "system"
)

// Skill represents a discovered skill with its metadata.
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Usage       string `json:"usage,omitempty"`
	Version     string `json:"version,omitempty"`
	Tier        Tier   `json:"tier"`
	Path        string `json:"path"` // filesystem path (or "embedded" for system)
}

// Resolver finds skills across the three tiers.
type Resolver struct {
	RigDir  string // e.g., ~/gt/gastown (empty to skip)
	TownDir string // e.g., ~/gt (empty to skip)
}

// Resolve finds a skill by name, returning the first match.
func (r *Resolver) Resolve(name string) (*Skill, error) {
	// Tier 1: rig
	if r.RigDir != "" {
		if s := r.checkDir(filepath.Join(r.RigDir, "skills"), name, TierRig); s != nil {
			return s, nil
		}
	}
	// Tier 2: town
	if r.TownDir != "" {
		if s := r.checkDir(filepath.Join(r.TownDir, "skills"), name, TierTown); s != nil {
			return s, nil
		}
	}
	// Tier 3: system (embedded)
	if s := r.checkEmbedded(name); s != nil {
		return s, nil
	}
	return nil, fmt.Errorf("skill %q not found. Run 'gt skill list' to see available skills", name)
}

// List returns all discoverable skills, deduplicated by name (highest tier wins).
func (r *Resolver) List() []Skill {
	seen := make(map[string]bool)
	var result []Skill

	add := func(skills []Skill) {
		for _, s := range skills {
			if !seen[s.Name] {
				seen[s.Name] = true
				result = append(result, s)
			}
		}
	}

	// Tier 1: rig
	if r.RigDir != "" {
		add(r.scanDir(filepath.Join(r.RigDir, "skills"), TierRig))
	}
	// Tier 2: town
	if r.TownDir != "" {
		add(r.scanDir(filepath.Join(r.TownDir, "skills"), TierTown))
	}
	// Tier 3: system
	add(r.scanEmbedded())

	return result
}

// Exec runs a resolved skill with the given args, connecting stdio.
func Exec(s *Skill, args []string) error {
	path := s.Path
	if s.Tier == TierSystem {
		// Extract embedded skill to temp file
		var err error
		path, err = extractEmbedded(s.Name)
		if err != nil {
			return fmt.Errorf("extracting system skill %q: %w", s.Name, err)
		}
		defer os.Remove(path)
	}

	cmd := exec.Command(path, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// checkDir checks for an executable skill in a directory.
func (r *Resolver) checkDir(dir, name string, tier Tier) *Skill {
	p := filepath.Join(dir, name)
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return nil
	}
	if info.Mode()&0111 == 0 {
		return nil // not executable
	}
	meta := parseMetadata(p)
	return &Skill{
		Name:        name,
		Description: meta.Description,
		Usage:       meta.Usage,
		Version:     meta.Version,
		Tier:        tier,
		Path:        p,
	}
}

// scanDir lists all executable skills in a directory.
func (r *Resolver) scanDir(dir string, tier Tier) []Skill {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var skills []Skill
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil || info.Mode()&0111 == 0 {
			continue
		}
		meta := parseMetadata(p)
		skills = append(skills, Skill{
			Name:        e.Name(),
			Description: meta.Description,
			Usage:       meta.Usage,
			Version:     meta.Version,
			Tier:        tier,
			Path:        p,
		})
	}
	return skills
}

// checkEmbedded checks for a skill in the embedded filesystem.
func (r *Resolver) checkEmbedded(name string) *Skill {
	data, err := systemSkillsFS.ReadFile("skills/" + name)
	if err != nil {
		return nil
	}
	meta := parseMetadataFromBytes(data)
	return &Skill{
		Name:        name,
		Description: meta.Description,
		Usage:       meta.Usage,
		Version:     meta.Version,
		Tier:        TierSystem,
		Path:        "embedded",
	}
}

// scanEmbedded lists all embedded system skills.
func (r *Resolver) scanEmbedded() []Skill {
	entries, err := systemSkillsFS.ReadDir("skills")
	if err != nil {
		return nil
	}
	var skills []Skill
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		data, err := systemSkillsFS.ReadFile("skills/" + e.Name())
		if err != nil {
			continue
		}
		meta := parseMetadataFromBytes(data)
		skills = append(skills, Skill{
			Name:        e.Name(),
			Description: meta.Description,
			Usage:       meta.Usage,
			Version:     meta.Version,
			Tier:        TierSystem,
			Path:        "embedded",
		})
	}
	return skills
}

// extractEmbedded writes an embedded skill to a temp file and returns its path.
func extractEmbedded(name string) (string, error) {
	data, err := systemSkillsFS.ReadFile("skills/" + name)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp("", "gt-skill-*")
	if err != nil {
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return "", err
	}
	tmp.Close()
	if err := os.Chmod(tmp.Name(), 0755); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// metadata holds parsed skill metadata from the comment header.
type metadata struct {
	Description string
	Usage       string
	Version     string
}

// parseMetadata reads TOML-style metadata from a skill file's comment header.
// Looks for lines between "+++ skill +++" and "+++ end +++" markers.
func parseMetadata(path string) metadata {
	f, err := os.Open(path)
	if err != nil {
		return metadata{Description: "(no description)"}
	}
	defer f.Close()

	return parseMetadataFromScanner(bufio.NewScanner(f))
}

// parseMetadataFromBytes parses metadata from raw file content.
func parseMetadataFromBytes(data []byte) metadata {
	return parseMetadataFromScanner(bufio.NewScanner(strings.NewReader(string(data))))
}

func parseMetadataFromScanner(scanner *bufio.Scanner) metadata {
	m := metadata{Description: "(no description)"}
	inBlock := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Strip leading comment chars
		line = strings.TrimLeft(line, "#/; ")

		if strings.Contains(line, "+++ skill +++") {
			inBlock = true
			continue
		}
		if strings.Contains(line, "+++ end +++") {
			break
		}
		if !inBlock {
			continue
		}

		key, val, ok := parseTomlLine(line)
		if !ok {
			continue
		}
		switch key {
		case "description":
			m.Description = val
		case "usage":
			m.Usage = val
		case "version":
			m.Version = val
		}
	}
	return m
}

// parseTomlLine extracts key = "value" from a TOML-like line.
func parseTomlLine(line string) (key, val string, ok bool) {
	idx := strings.Index(line, "=")
	if idx < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	val = strings.TrimSpace(line[idx+1:])
	val = strings.Trim(val, `"'`)
	return key, val, true
}
