package envelope

// Feature: agent-envelopes
// Property 10: Polecat health classification
// Property 11: Witness health report count invariant

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

// genPolecatState draws a random PolecatState with arbitrary boolean flags
// and a LastActivity time within ±2 hours of the reference time.
func genPolecatState(t *rapid.T, now time.Time) PolecatState {
	offsetSec := rapid.Int64Range(-7200, 7200).Draw(t, "activityOffsetSec")
	return PolecatState{
		SessionAlive: rapid.Bool().Draw(t, "sessionAlive"),
		HookActive:   rapid.Bool().Draw(t, "hookActive"),
		LastActivity: now.Add(time.Duration(offsetSec) * time.Second),
	}
}

// genStalledThreshold draws a positive duration between 1s and 30min.
func genStalledThreshold(t *rapid.T) time.Duration {
	sec := rapid.Int64Range(1, 1800).Draw(t, "thresholdSec")
	return time.Duration(sec) * time.Second
}

// expectedClassification computes the expected classification using the same
// rules documented in witness.go, serving as an independent oracle.
func expectedClassification(state PolecatState, now time.Time, threshold time.Duration) PolecatClassification {
	switch {
	case !state.SessionAlive && state.HookActive:
		return ClassZombie
	case state.SessionAlive && state.HookActive:
		if now.Sub(state.LastActivity) > threshold {
			return ClassStalled
		}
		return ClassWorking
	default:
		return ClassIdle
	}
}

// allClassifications is the complete set of valid classifications.
var allClassifications = []PolecatClassification{
	ClassWorking, ClassIdle, ClassStalled, ClassZombie,
}

// **Validates: Requirements 5.2, 5.3**
// Property 10: Polecat health classification
// Generate random polecat states (session alive/dead, hook active/inactive,
// activity time), verify correct classification as zombie/stalled/working/idle
// and mutual exclusivity.
func TestPropertyPolecatHealthClassification(t *testing.T) {
	t.Run("classification_matches_rules", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			now := time.Now()
			state := genPolecatState(t, now)
			threshold := genStalledThreshold(t)

			got := ClassifyPolecat(state, now, threshold)
			want := expectedClassification(state, now, threshold)

			if got != want {
				t.Fatalf(
					"ClassifyPolecat(%+v, threshold=%v) = %q, want %q",
					state, threshold, got, want,
				)
			}
		})
	})

	t.Run("mutual_exclusivity", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			now := time.Now()
			state := genPolecatState(t, now)
			threshold := genStalledThreshold(t)

			got := ClassifyPolecat(state, now, threshold)

			// Verify the result is one of the known classifications.
			valid := false
			for _, c := range allClassifications {
				if got == c {
					valid = true
					break
				}
			}
			if !valid {
				t.Fatalf("ClassifyPolecat returned unknown classification %q", got)
			}

			// Verify mutual exclusivity: the result matches exactly one
			// classification rule.
			matchCount := 0
			for _, c := range allClassifications {
				if got == c {
					matchCount++
				}
			}
			if matchCount != 1 {
				t.Fatalf("classification %q matched %d categories, want exactly 1", got, matchCount)
			}
		})
	})

	t.Run("zombie_requires_dead_session_active_hook", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			now := time.Now()
			state := genPolecatState(t, now)
			threshold := genStalledThreshold(t)

			got := ClassifyPolecat(state, now, threshold)
			if got == ClassZombie {
				if state.SessionAlive {
					t.Fatal("zombie classification but session is alive")
				}
				if !state.HookActive {
					t.Fatal("zombie classification but hook is inactive")
				}
			}
		})
	})

	t.Run("stalled_requires_live_session_active_hook_inactive", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			now := time.Now()
			state := genPolecatState(t, now)
			threshold := genStalledThreshold(t)

			got := ClassifyPolecat(state, now, threshold)
			if got == ClassStalled {
				if !state.SessionAlive {
					t.Fatal("stalled classification but session is dead")
				}
				if !state.HookActive {
					t.Fatal("stalled classification but hook is inactive")
				}
				if now.Sub(state.LastActivity) <= threshold {
					t.Fatalf("stalled classification but inactivity %v <= threshold %v",
						now.Sub(state.LastActivity), threshold)
				}
			}
		})
	})
}

// **Validates: Requirements 5.5**
// Property 11: Witness health report count invariant
// Generate random count distributions, verify
// polecat_count == working + idle + stalled + zombie.
func TestPropertyWitnessHealthReportCountInvariant(t *testing.T) {
	t.Run("count_sum_equals_total", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			now := time.Now()
			threshold := genStalledThreshold(t)

			n := rapid.IntRange(0, 20).Draw(t, "polecatCount")
			states := make([]PolecatState, n)
			for i := range states {
				states[i] = genPolecatState(t, now)
			}

			report := BuildHealthReport(states, now, threshold)

			sum := report.WorkingCount + report.IdleCount + report.StalledCount + report.ZombieCount
			if report.PolecatCount != sum {
				t.Fatalf(
					"PolecatCount=%d != working(%d)+idle(%d)+stalled(%d)+zombie(%d)=%d",
					report.PolecatCount,
					report.WorkingCount, report.IdleCount,
					report.StalledCount, report.ZombieCount,
					sum,
				)
			}
		})
	})

	t.Run("count_equals_input_length", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			now := time.Now()
			threshold := genStalledThreshold(t)

			n := rapid.IntRange(0, 20).Draw(t, "polecatCount")
			states := make([]PolecatState, n)
			for i := range states {
				states[i] = genPolecatState(t, now)
			}

			report := BuildHealthReport(states, now, threshold)

			if report.PolecatCount != len(states) {
				t.Fatalf("PolecatCount=%d != len(states)=%d", report.PolecatCount, len(states))
			}
		})
	})

	t.Run("individual_counts_match_classifications", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			now := time.Now()
			threshold := genStalledThreshold(t)

			n := rapid.IntRange(0, 20).Draw(t, "polecatCount")
			states := make([]PolecatState, n)
			for i := range states {
				states[i] = genPolecatState(t, now)
			}

			report := BuildHealthReport(states, now, threshold)

			// Independently count classifications.
			var working, idle, stalled, zombie int
			for _, s := range states {
				switch ClassifyPolecat(s, now, threshold) {
				case ClassWorking:
					working++
				case ClassIdle:
					idle++
				case ClassStalled:
					stalled++
				case ClassZombie:
					zombie++
				}
			}

			if report.WorkingCount != working {
				t.Fatalf("WorkingCount=%d, want %d", report.WorkingCount, working)
			}
			if report.IdleCount != idle {
				t.Fatalf("IdleCount=%d, want %d", report.IdleCount, idle)
			}
			if report.StalledCount != stalled {
				t.Fatalf("StalledCount=%d, want %d", report.StalledCount, stalled)
			}
			if report.ZombieCount != zombie {
				t.Fatalf("ZombieCount=%d, want %d", report.ZombieCount, zombie)
			}
		})
	})
}
