package envelope

// Feature: agent-envelopes, Property 19: Serialization round-trip

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// ---------------------------------------------------------------------------
// Generators
// ---------------------------------------------------------------------------

func genString(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-zA-Z0-9_/-]{0,32}`).Draw(t, label)
}

func genNonEmptyStr(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-zA-Z0-9_/-]{1,32}`).Draw(t, label)
}

func genStringSlice(t *rapid.T, label string) []string {
	n := rapid.IntRange(0, 5).Draw(t, label+"Len")
	if n == 0 {
		return nil
	}
	s := make([]string, n)
	for i := range s {
		s[i] = genNonEmptyStr(t, label)
	}
	return s
}

func genTime(t *rapid.T, label string) time.Time {
	// Use seconds precision to avoid sub-second JSON round-trip issues.
	sec := rapid.Int64Range(1_000_000_000, 2_000_000_000).Draw(t, label)
	return time.Unix(sec, 0).UTC()
}

func genDuration(t *rapid.T, label string) time.Duration {
	return time.Duration(rapid.Int64Range(0, int64(2*time.Hour)).Draw(t, label))
}

func genBudget(t *rapid.T) Budget {
	return Budget{
		MaxTokens:   rapid.IntRange(0, 500_000).Draw(t, "maxTokens"),
		MaxWallTime: genDuration(t, "maxWallTime"),
	}
}

func genRetryPolicy(t *rapid.T) RetryPolicy {
	return RetryPolicy{
		MaxRetries: rapid.IntRange(0, 10).Draw(t, "maxRetries"),
		Backoff:    genDuration(t, "backoff"),
	}
}

func genTransition(t *rapid.T) Transition {
	return Transition{
		EnvelopeID: genNonEmptyStr(t, "envID"),
		Role:       genNonEmptyStr(t, "role"),
		From:       genState(t),
		To:         genState(t),
		Timestamp:  genTime(t, "ts"),
		Error:      genString(t, "err"),
	}
}

func genEnvelope(t *rapid.T) Envelope {
	nTrans := rapid.IntRange(0, 5).Draw(t, "nTrans")
	var trans []Transition
	if nTrans > 0 {
		trans = make([]Transition, nTrans)
		for i := range trans {
			trans[i] = genTransition(t)
		}
	}
	return Envelope{
		ID:           genNonEmptyStr(t, "id"),
		Role:         genNonEmptyStr(t, "role"),
		State:        genState(t),
		Budget:       genBudget(t),
		RetryPolicy:  genRetryPolicy(t),
		TokensUsed:   rapid.IntRange(0, 1_000_000).Draw(t, "tokensUsed"),
		RetryCount:   rapid.IntRange(0, 10).Draw(t, "retryCount"),
		DispatchedAt: genTime(t, "dispatchedAt"),
		Transitions:  trans,
		LastError:    genString(t, "lastError"),
	}
}

func genPolecatInput(t *rapid.T) PolecatInput {
	return PolecatInput{
		BeadID:      genNonEmptyStr(t, "beadID"),
		FormulaName: genNonEmptyStr(t, "formulaName"),
		RigName:     genNonEmptyStr(t, "rigName"),
	}
}

func genTestResults(t *rapid.T) TestResults {
	return TestResults{
		PassCount: rapid.IntRange(0, 1000).Draw(t, "pass"),
		FailCount: rapid.IntRange(0, 1000).Draw(t, "fail"),
		SkipCount: rapid.IntRange(0, 1000).Draw(t, "skip"),
	}
}

func genPolecatOutput(t *rapid.T) PolecatOutput {
	nFiles := rapid.IntRange(0, 5).Draw(t, "nFiles")
	var files []string
	if nFiles > 0 {
		files = make([]string, nFiles)
		for i := range files {
			files[i] = genNonEmptyStr(t, "file")
		}
	}
	statuses := []string{"COMPLETED", "ESCALATED", "DEFERRED"}
	return PolecatOutput{
		Branch:       genNonEmptyStr(t, "branch"),
		FilesChanged: files,
		TestResults:  genTestResults(t),
		Status:       statuses[rapid.IntRange(0, 2).Draw(t, "statusIdx")],
	}
}

func genRefineryInputStruct(t *rapid.T) RefineryInput {
	return RefineryInput{
		Branch:  genNonEmptyStr(t, "branch"),
		IssueID: genNonEmptyStr(t, "issueID"),
		Polecat: genNonEmptyStr(t, "polecat"),
		RigName: genNonEmptyStr(t, "rigName"),
	}
}

func genRefineryOutputStruct(t *rapid.T) RefineryOutput {
	statuses := []string{"MERGED", "FAILED", "CONFLICT"}
	return RefineryOutput{
		MergeStatus: statuses[rapid.IntRange(0, 2).Draw(t, "statusIdx")],
		MergeCommit: genString(t, "mergeCommit"),
		Error:       genString(t, "error"),
	}
}

func genWitnessHealthReport(t *rapid.T) WitnessHealthReport {
	return WitnessHealthReport{
		PolecatCount: rapid.IntRange(0, 100).Draw(t, "polecatCount"),
		WorkingCount: rapid.IntRange(0, 100).Draw(t, "workingCount"),
		IdleCount:    rapid.IntRange(0, 100).Draw(t, "idleCount"),
		StalledCount: rapid.IntRange(0, 100).Draw(t, "stalledCount"),
		ZombieCount:  rapid.IntRange(0, 100).Draw(t, "zombieCount"),
		ActionsTaken: genStringSlice(t, "actions"),
	}
}

func genDeaconPatrolReport(t *rapid.T) DeaconPatrolReport {
	return DeaconPatrolReport{
		ChecksPerformed: genStringSlice(t, "checks"),
		IssuesDetected:  genStringSlice(t, "issues"),
		ActionsTaken:    genStringSlice(t, "actions"),
		Escalations:     genStringSlice(t, "escalations"),
	}
}

func genMapStringFloat64(t *rapid.T, label string) map[string]float64 {
	n := rapid.IntRange(0, 5).Draw(t, label+"Len")
	if n == 0 {
		return nil
	}
	m := make(map[string]float64, n)
	for i := 0; i < n; i++ {
		k := genNonEmptyStr(t, label+"Key")
		// Use integer-valued floats to avoid floating-point precision issues.
		v := float64(rapid.IntRange(-1000, 1000).Draw(t, label+"Val"))
		m[k] = v
	}
	return m
}

func genMapStringString(t *rapid.T, label string) map[string]string {
	n := rapid.IntRange(0, 5).Draw(t, label+"Len")
	if n == 0 {
		return nil
	}
	m := make(map[string]string, n)
	for i := 0; i < n; i++ {
		k := genNonEmptyStr(t, label+"Key")
		v := genNonEmptyStr(t, label+"Val")
		m[k] = v
	}
	return m
}

func genConvoyStatus(t *rapid.T) ConvoyStatus {
	return ConvoyStatus{
		ID:       genNonEmptyStr(t, "convoyID"),
		Status:   genNonEmptyStr(t, "convoyStatus"),
		Progress: genString(t, "progress"),
	}
}

func genTickReport(t *rapid.T) TickReport {
	nConvoys := rapid.IntRange(0, 5).Draw(t, "nConvoys")
	var convoys []ConvoyStatus
	if nConvoys > 0 {
		convoys = make([]ConvoyStatus, nConvoys)
		for i := range convoys {
			convoys[i] = genConvoyStatus(t)
		}
	}
	return TickReport{
		Timestamp:       genTime(t, "timestamp"),
		Metrics:         genMapStringFloat64(t, "metrics"),
		ConvoyStatuses:  convoys,
		EscalationCount: rapid.IntRange(0, 100).Draw(t, "escalationCount"),
		AgentHealth:     genMapStringString(t, "agentHealth"),
		LLMDecisions:    genStringSlice(t, "llmDecisions"),
		Duration:        genDuration(t, "duration"),
	}
}


// ---------------------------------------------------------------------------
// Round-trip helper
// ---------------------------------------------------------------------------

// assertJSONRoundTrip marshals v to JSON, unmarshals into a new value of the
// same type, and checks that the result is deeply equal to the original.
func assertJSONRoundTrip[T any](t *rapid.T, label string, v T) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("%s: json.Marshal failed: %v", label, err)
	}
	var got T
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("%s: json.Unmarshal failed: %v\nJSON: %s", label, err, string(data))
	}
	if !reflect.DeepEqual(v, got) {
		t.Fatalf("%s: round-trip mismatch\noriginal: %+v\ngot:      %+v\nJSON:     %s",
			label, v, got, string(data))
	}
}

// ---------------------------------------------------------------------------
// Property test
// ---------------------------------------------------------------------------

// **Validates: Requirements 1.8, 14.1, 14.2, 14.3, 14.4**
// Property 19: Serialization round-trip
// Generate random instances of Envelope, Transition, PolecatInput,
// PolecatOutput, RefineryInput, RefineryOutput, TickReport,
// WitnessHealthReport, DeaconPatrolReport — marshal to JSON and unmarshal
// back, verify equality.
func TestPropertySerializationRoundTrip(t *testing.T) {
	t.Run("Envelope", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "Envelope", genEnvelope(t))
		})
	})

	t.Run("Transition", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "Transition", genTransition(t))
		})
	})

	t.Run("PolecatInput", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "PolecatInput", genPolecatInput(t))
		})
	})

	t.Run("PolecatOutput", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "PolecatOutput", genPolecatOutput(t))
		})
	})

	t.Run("RefineryInput", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "RefineryInput", genRefineryInputStruct(t))
		})
	})

	t.Run("RefineryOutput", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "RefineryOutput", genRefineryOutputStruct(t))
		})
	})

	t.Run("WitnessHealthReport", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "WitnessHealthReport", genWitnessHealthReport(t))
		})
	})

	t.Run("DeaconPatrolReport", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "DeaconPatrolReport", genDeaconPatrolReport(t))
		})
	})

	t.Run("TickReport", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			assertJSONRoundTrip(t, "TickReport", genTickReport(t))
		})
	})
}
