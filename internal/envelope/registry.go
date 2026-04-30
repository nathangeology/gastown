package envelope

import (
	"fmt"
	"time"
)

// Registry maps role names to their EnvelopeDef.
type Registry struct {
	defs map[string]*EnvelopeDef
}

// NewRegistry creates an empty Registry.
func NewRegistry() *Registry {
	return &Registry{defs: make(map[string]*EnvelopeDef)}
}

// Lookup returns the EnvelopeDef for a role, or an error if unregistered.
func (r *Registry) Lookup(role string) (*EnvelopeDef, error) {
	def, ok := r.defs[role]
	if !ok {
		return nil, fmt.Errorf("envelope: unregistered role %q", role)
	}
	return def, nil
}

// Register adds or updates an EnvelopeDef for a role.
func (r *Registry) Register(def *EnvelopeDef) {
	r.defs[def.Role] = def
}

// Role name constants for built-in roles.
const (
	RolePolecat          = "polecat"
	RoleSecurityReviewer = "security_reviewer"
	RoleQualityReviewer  = "quality_reviewer"
	RoleMayorTick        = "mayor_tick"
	RoleWitnessHealth    = "witness_health"
	RoleDeaconPatrol     = "deacon_patrol"
)

// NewDefaultRegistry returns a registry pre-populated with all built-in role
// definitions and their default budgets per Requirement 2.7.
func NewDefaultRegistry() *Registry {
	r := NewRegistry()

	r.Register(&EnvelopeDef{
		Role:        RolePolecat,
		Budget:      Budget{MaxTokens: 200_000, MaxWallTime: 30 * time.Minute},
		RetryPolicy: RetryPolicy{MaxRetries: 1},
	})
	r.Register(&EnvelopeDef{
		Role:        RoleSecurityReviewer,
		Budget:      Budget{MaxTokens: 50_000, MaxWallTime: 10 * time.Minute},
		RetryPolicy: RetryPolicy{MaxRetries: 1},
	})
	r.Register(&EnvelopeDef{
		Role:        RoleQualityReviewer,
		Budget:      Budget{MaxTokens: 50_000, MaxWallTime: 10 * time.Minute},
		RetryPolicy: RetryPolicy{MaxRetries: 1},
	})
	r.Register(&EnvelopeDef{
		Role:        RoleMayorTick,
		Budget:      Budget{MaxTokens: 20_000, MaxWallTime: 5 * time.Minute},
		RetryPolicy: RetryPolicy{MaxRetries: 0},
	})
	r.Register(&EnvelopeDef{
		Role:        RoleWitnessHealth,
		Budget:      Budget{MaxTokens: 10_000, MaxWallTime: 2 * time.Minute},
		RetryPolicy: RetryPolicy{MaxRetries: 0},
	})
	r.Register(&EnvelopeDef{
		Role:        RoleDeaconPatrol,
		Budget:      Budget{MaxTokens: 10_000, MaxWallTime: 2 * time.Minute},
		RetryPolicy: RetryPolicy{MaxRetries: 0},
	})

	return r
}
