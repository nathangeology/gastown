package envelope

// Feature: agent-envelopes, Property 5: Registry lookup correctness

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

// genRoleName draws a random role name string.
func genRoleName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{0,15}`).Draw(t, label)
}

// genEnvelopeDef builds a random EnvelopeDef for the given role.
func genEnvelopeDef(t *rapid.T, role string) *EnvelopeDef {
	return &EnvelopeDef{
		Role: role,
		Budget: Budget{
			MaxTokens:   rapid.IntRange(1000, 500_000).Draw(t, "maxTokens"),
			MaxWallTime: time.Duration(rapid.Int64Range(int64(time.Minute), int64(time.Hour)).Draw(t, "maxWallTime")),
		},
		RetryPolicy: RetryPolicy{
			MaxRetries: rapid.IntRange(0, 5).Draw(t, "maxRetries"),
		},
	}
}

// **Validates: Requirements 1.7**
// Property 5: Registry lookup correctness
// Generate random role names, register a subset, verify Lookup returns correct
// def for registered roles and error for unregistered.
func TestPropertyRegistryLookup(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		reg := NewRegistry()

		// Generate a random set of unique role names.
		numRoles := rapid.IntRange(1, 20).Draw(t, "numRoles")
		allRoles := make([]string, 0, numRoles)
		seen := make(map[string]bool)
		for i := 0; i < numRoles; i++ {
			role := genRoleName(t, "role")
			if seen[role] {
				continue
			}
			seen[role] = true
			allRoles = append(allRoles, role)
		}
		if len(allRoles) == 0 {
			return
		}

		// Randomly select a subset to register.
		registered := make(map[string]*EnvelopeDef)
		for _, role := range allRoles {
			if rapid.Bool().Draw(t, "register_"+role) {
				def := genEnvelopeDef(t, role)
				reg.Register(def)
				registered[role] = def
			}
		}

		// --- Sub-property A: Lookup returns correct def for registered roles ---
		for role, wantDef := range registered {
			gotDef, err := reg.Lookup(role)
			if err != nil {
				t.Fatalf("Lookup(%q) returned error for registered role: %v", role, err)
			}
			if gotDef.Role != wantDef.Role {
				t.Fatalf("Lookup(%q).Role = %q, want %q", role, gotDef.Role, wantDef.Role)
			}
			if gotDef.Budget.MaxTokens != wantDef.Budget.MaxTokens {
				t.Fatalf("Lookup(%q).Budget.MaxTokens = %d, want %d", role, gotDef.Budget.MaxTokens, wantDef.Budget.MaxTokens)
			}
			if gotDef.Budget.MaxWallTime != wantDef.Budget.MaxWallTime {
				t.Fatalf("Lookup(%q).Budget.MaxWallTime = %v, want %v", role, gotDef.Budget.MaxWallTime, wantDef.Budget.MaxWallTime)
			}
			if gotDef.RetryPolicy.MaxRetries != wantDef.RetryPolicy.MaxRetries {
				t.Fatalf("Lookup(%q).RetryPolicy.MaxRetries = %d, want %d", role, gotDef.RetryPolicy.MaxRetries, wantDef.RetryPolicy.MaxRetries)
			}
		}

		// --- Sub-property B: Lookup returns error for unregistered roles ---
		for _, role := range allRoles {
			if _, isRegistered := registered[role]; isRegistered {
				continue
			}
			_, err := reg.Lookup(role)
			if err == nil {
				t.Fatalf("Lookup(%q) returned nil error for unregistered role", role)
			}
		}

		// --- Sub-property C: Register overwrites existing entries ---
		for role := range registered {
			updatedDef := genEnvelopeDef(t, role)
			reg.Register(updatedDef)

			gotDef, err := reg.Lookup(role)
			if err != nil {
				t.Fatalf("Lookup(%q) returned error after overwrite: %v", role, err)
			}
			if gotDef.Budget.MaxTokens != updatedDef.Budget.MaxTokens {
				t.Fatalf("after overwrite Lookup(%q).Budget.MaxTokens = %d, want %d",
					role, gotDef.Budget.MaxTokens, updatedDef.Budget.MaxTokens)
			}
			if gotDef.Budget.MaxWallTime != updatedDef.Budget.MaxWallTime {
				t.Fatalf("after overwrite Lookup(%q).Budget.MaxWallTime = %v, want %v",
					role, gotDef.Budget.MaxWallTime, updatedDef.Budget.MaxWallTime)
			}
			if gotDef.RetryPolicy.MaxRetries != updatedDef.RetryPolicy.MaxRetries {
				t.Fatalf("after overwrite Lookup(%q).RetryPolicy.MaxRetries = %d, want %d",
					role, gotDef.RetryPolicy.MaxRetries, updatedDef.RetryPolicy.MaxRetries)
			}
		}
	})
}
