package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/steveyegge/gastown/internal/skill"
	"github.com/steveyegge/gastown/internal/workspace"
)

var skillCmd = &cobra.Command{
	Use:     "skill",
	GroupID: GroupWork,
	Short:   "Discover and run reusable skills",
	Long: `Discover and run reusable skills (executable tools).

Skills are executable files found via three-tier resolution:
  1. <rig>/skills/     (rig-specific)
  2. <town>/skills/    (town-wide)
  3. system embedded   (factory defaults)

First match wins. Skills have optional TOML metadata in comment headers.

Commands:
  list              List available skills across all tiers
  show <name>       Show skill metadata
  exec <name> ...   Execute a skill with arguments`,
	RunE: requireSubcommand,
}

var skillListCmd = &cobra.Command{
	Use:   "list",
	Short: "List available skills",
	RunE:  runSkillList,
}

var skillShowCmd = &cobra.Command{
	Use:   "show <name>",
	Short: "Show skill metadata",
	Args:  cobra.ExactArgs(1),
	RunE:  runSkillShow,
}

var skillExecCmd = &cobra.Command{
	Use:                "exec <name> [args...]",
	Short:              "Execute a skill",
	Args:               cobra.MinimumNArgs(1),
	DisableFlagParsing: true,
	RunE:               runSkillExec,
}

func init() {
	skillCmd.AddCommand(skillListCmd)
	skillCmd.AddCommand(skillShowCmd)
	skillCmd.AddCommand(skillExecCmd)
	rootCmd.AddCommand(skillCmd)

	beadsExemptCommands["skill"] = true
}

func newResolver() *skill.Resolver {
	r := &skill.Resolver{}

	townRoot, _ := workspace.FindFromCwd()
	if townRoot != "" {
		r.TownDir = townRoot

		// Detect rig from cwd
		cwd, err := os.Getwd()
		if err == nil {
			rel, err := filepath.Rel(townRoot, cwd)
			if err == nil {
				parts := strings.Split(rel, string(filepath.Separator))
				if len(parts) > 0 && parts[0] != "." && parts[0] != "" {
					rigDir := filepath.Join(townRoot, parts[0])
					if info, err := os.Stat(rigDir); err == nil && info.IsDir() {
						r.RigDir = rigDir
					}
				}
			}
		}
	}
	return r
}

func runSkillList(_ *cobra.Command, _ []string) error {
	r := newResolver()
	skills := r.List()

	if len(skills) == 0 {
		fmt.Println("No skills found.")
		fmt.Println("\nPlace executable files in <rig>/skills/ or <town>/skills/ to add skills.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintf(w, "  Name\tTier\tDescription\n")
	fmt.Fprintf(w, "  ────\t────\t───────────\n")
	for _, s := range skills {
		fmt.Fprintf(w, "  %s\t%s\t%s\n", s.Name, s.Tier, s.Description)
	}
	w.Flush()
	return nil
}

func runSkillShow(_ *cobra.Command, args []string) error {
	r := newResolver()
	s, err := r.Resolve(args[0])
	if err != nil {
		return err
	}

	fmt.Printf("Name:        %s\n", s.Name)
	fmt.Printf("Tier:        %s\n", s.Tier)
	fmt.Printf("Description: %s\n", s.Description)
	if s.Usage != "" {
		fmt.Printf("Usage:       %s\n", s.Usage)
	}
	if s.Version != "" {
		fmt.Printf("Version:     %s\n", s.Version)
	}
	if s.Tier != skill.TierSystem {
		fmt.Printf("Path:        %s\n", s.Path)
	}
	return nil
}

func runSkillExec(_ *cobra.Command, args []string) error {
	r := newResolver()
	s, err := r.Resolve(args[0])
	if err != nil {
		return err
	}
	return skill.Exec(s, args[1:])
}
