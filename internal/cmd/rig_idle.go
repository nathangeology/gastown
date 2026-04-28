package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/steveyegge/gastown/internal/config"
	"github.com/steveyegge/gastown/internal/refinery"
	"github.com/steveyegge/gastown/internal/session"
	"github.com/steveyegge/gastown/internal/style"
	"github.com/steveyegge/gastown/internal/tmux"
	"github.com/steveyegge/gastown/internal/wisp"
	"github.com/steveyegge/gastown/internal/witness"
)

var rigIdleCmd = &cobra.Command{
	Use:   "idle <rig>...",
	Short: "Idle one or more rigs (stops agents, auto-boots on demand)",
	Long: `Idle rigs to reduce token consumption during inactivity.

Unlike parking, idled rigs are automatically booted when work is slung
to them or when they receive a nudge. This is typically done by the
daemon's auto-idle detection, but can also be run manually.`,
	Args: cobra.MinimumNArgs(1),
	RunE: runRigIdle,
}

var rigUnidleCmd = &cobra.Command{
	Use:   "unidle <rig>...",
	Short: "Unidle one or more rigs (allows daemon to restart agents)",
	Args:  cobra.MinimumNArgs(1),
	RunE:  runRigUnidle,
}

func init() {
	rigCmd.AddCommand(rigIdleCmd)
	rigCmd.AddCommand(rigUnidleCmd)
}

func runRigIdle(cmd *cobra.Command, args []string) error {
	for _, name := range args {
		if err := idleOneRig(name); err != nil {
			return err
		}
	}
	return nil
}

func runRigUnidle(cmd *cobra.Command, args []string) error {
	for _, name := range args {
		if err := unidleOneRig(name); err != nil {
			return err
		}
	}
	return nil
}

func idleOneRig(rigName string) error {
	townRoot, r, err := getRig(rigName)
	if err != nil {
		return err
	}

	fmt.Printf("Idling rig %s...\n", style.Bold.Render(rigName))

	var stoppedAgents []string
	t := tmux.NewTmux()

	// Stop witness if running
	witnessSession := session.WitnessSessionName(session.PrefixFor(rigName))
	if running, _ := t.HasSession(witnessSession); running {
		fmt.Printf("  Stopping witness...\n")
		witMgr := witness.NewManager(r)
		if err := witMgr.Stop(); err != nil {
			fmt.Printf("  %s Failed to stop witness: %v\n", style.Warning.Render("!"), err)
		} else {
			stoppedAgents = append(stoppedAgents, "Witness stopped")
		}
	}

	// Stop refinery if running
	refinerySession := session.RefinerySessionName(session.PrefixFor(rigName))
	if running, _ := t.HasSession(refinerySession); running {
		fmt.Printf("  Stopping refinery...\n")
		refMgr := refinery.NewManager(r)
		if err := refMgr.Stop(); err != nil {
			fmt.Printf("  %s Failed to stop refinery: %v\n", style.Warning.Render("!"), err)
		} else {
			stoppedAgents = append(stoppedAgents, "Refinery stopped")
		}
	}

	// Set idled status in wisp layer
	wispCfg := wisp.NewConfig(townRoot, rigName)
	if err := wispCfg.Set(RigStatusKey, RigStatusIdled); err != nil {
		return fmt.Errorf("setting idled status: %w", err)
	}

	fmt.Printf("%s Rig %s idled\n", style.Success.Render("✓"), rigName)
	for _, msg := range stoppedAgents {
		fmt.Printf("  %s\n", msg)
	}
	fmt.Printf("  Will auto-boot on sling or nudge\n")

	return nil
}

func unidleOneRig(rigName string) error {
	townRoot, _, err := getRig(rigName)
	if err != nil {
		return err
	}

	// Only clear if actually idled (don't clear parked/docked)
	wispCfg := wisp.NewConfig(townRoot, rigName)
	if wispCfg.GetString(RigStatusKey) != RigStatusIdled {
		fmt.Printf("%s Rig %s is not idled\n", style.Dim.Render("○"), rigName)
		return nil
	}

	if err := wispCfg.Unset(RigStatusKey); err != nil {
		return fmt.Errorf("clearing idled status: %w", err)
	}

	fmt.Printf("%s Rig %s unidled\n", style.Success.Render("✓"), rigName)
	fmt.Printf("  Daemon can now auto-restart agents\n")

	return nil
}

// IsRigIdled checks if a rig is in the auto-idled state.
func IsRigIdled(townRoot, rigName string) bool {
	wispCfg := wisp.NewConfig(townRoot, rigName)
	return wispCfg.GetString(RigStatusKey) == RigStatusIdled
}

// AutoBootIdledRig checks if a rig is idled and boots it if so.
// Returns true if the rig was idled and has been booted.
func AutoBootIdledRig(townRoot, rigName string) bool {
	if !IsRigIdled(townRoot, rigName) {
		return false
	}

	// Clear idled status first so daemon can restart agents
	wispCfg := wisp.NewConfig(townRoot, rigName)
	if err := wispCfg.Unset(RigStatusKey); err != nil {
		fmt.Printf("  %s Failed to unidle rig %s: %v\n", style.Warning.Render("!"), rigName, err)
		return false
	}

	fmt.Printf("  %s Auto-booting idled rig %s\n", style.Bold.Render("→"), rigName)

	// Boot is handled by wakeRigAgents / gt rig boot in the caller
	return true
}

// resolveIdlePolicyForRig returns the effective idle policy for a rig.
// Checks rig-level settings first, then falls back to town-level.
func resolveIdlePolicyForRig(townRoot, rigName string) *config.IdlePolicy {
	// Check rig-level settings first
	rigPath := filepath.Join(townRoot, rigName)
	rigSettings, err := config.LoadRigSettings(filepath.Join(rigPath, "settings"))
	if err == nil && rigSettings != nil && rigSettings.IdlePolicy != nil {
		return rigSettings.IdlePolicy
	}

	// Fall back to town-level
	townSettings, err := config.LoadTownSettings(townRoot)
	if err == nil && townSettings != nil {
		return townSettings.IdlePolicy
	}
	return nil
}
