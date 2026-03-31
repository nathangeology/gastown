# Implementation Plan: Agent Envelopes

## Overview

Implement deterministic envelope state machines around Gas Town agent roles, a multi-stage review pipeline, a metrics aggregation system, and a Mayor deterministic tick scheduler. Work proceeds foundation-first: envelope framework → metrics → review pipeline → per-role integration → Mayor tick → dashboard. All new code lives in `internal/envelope/`, `internal/review/`, and `internal/metrics/`. Existing files are modified only after new packages are built and tested.

## Tasks

- [x] 1. Set up feature branch and package structure
  - Create a new git branch `feature/agent-envelopes` from main
  - Create directory stubs: `internal/envelope/`, `internal/review/`, `internal/metrics/`
  - Add `modernc.org/sqlite` and `github.com/flyingmutant/rapid` to `go.mod`
  - Verify `make build` and `go test ./...` still pass
  - _Requirements: 15.6_

- [x] 2. Implement envelope state machine framework
  - [x] 2.1 Implement core types and state machine (`internal/envelope/envelope.go`)
    - Define `State` constants (INITIALIZING, VALIDATING_INPUT, DISPATCHED, RUNNING, VALIDATING_OUTPUT, COMPLETED, FAILED, TIMED_OUT, RETRYING, ESCALATED)
    - Define `Transition`, `Budget`, `RetryPolicy`, `EnvelopeDef` structs
    - Implement `Envelope` struct with `Transition()`, `CheckBudget()`, `RecordTokens()`, `CheckTimeout()` methods
    - Implement valid transition table: only allowed `(from, to)` pairs succeed; invalid transitions return error
    - Emit `Transition` event on each state change with envelope ID, role, from, to, timestamp
    - _Requirements: 1.1, 1.2, 2.1, 2.2, 2.3, 2.4_

  - [x] 2.2 Write property test: Envelope state machine validity (Property 1)
    - **Property 1: Envelope state machine validity**
    - Generate random transition sequences, verify state is always one of the defined states and only valid transitions succeed
    - **Validates: Requirements 1.1**

  - [x] 2.3 Write property test: Transition event completeness (Property 2)
    - **Property 2: Transition event completeness**
    - Generate random valid transitions, verify emitted event has non-empty envelope ID, non-empty role, correct from/to states, monotonic timestamps
    - **Validates: Requirements 1.2**

  - [x] 2.4 Write property test: Wall-time timeout enforcement (Property 6)
    - **Property 6: Wall-time timeout enforcement**
    - Generate random budgets and elapsed times, verify CheckTimeout returns true iff elapsed > max_wall_time
    - **Validates: Requirements 2.1, 2.2**

  - [x] 2.5 Write property test: Token budget enforcement (Property 7)
    - **Property 7: Token budget enforcement**
    - Generate random token sequences and budgets, verify cumulative tracking and CheckBudget correctness
    - **Validates: Requirements 2.3, 2.4**

  - [x] 2.6 Write property test: Retry policy execution (Property 8)
    - **Property 8: Retry policy execution**
    - Generate random retry policies and failure counts, verify RETRYING→DISPATCHED when retries remain, ESCALATED when exhausted
    - **Validates: Requirements 2.5, 2.6**

- [x] 3. Implement I/O contract validation (`internal/envelope/contracts.go`)
  - [x] 3.1 Implement contract validation engine
    - Implement `ValidateInput()` and `ValidateOutput()` using struct tag-based validation (`required`, `oneof`, `min`/`max`)
    - Define `ValidationError` type with field name and message
    - _Requirements: 1.3, 1.4, 1.5, 1.6_

  - [x] 3.2 Define per-role contract structs
    - `PolecatInput` (bead_id, formula_name, rig_name — all required)
    - `PolecatOutput` (branch, files_changed, test_results, status — status oneof COMPLETED/ESCALATED/DEFERRED)
    - `RefineryInput` (branch, issue_id, polecat, rig_name — all required)
    - `RefineryOutput` (merge_status oneof MERGED/FAILED/CONFLICT, merge_commit, error)
    - `SecurityReviewerInput` (diff, branch, issue_id, rig_name — all required)
    - `QualityReviewerInput` (diff, branch, issue_id, rig_name, context — all required)
    - `TestResults` struct (pass_count, fail_count, skip_count — min=0)
    - _Requirements: 3.1, 3.2, 6.1, 6.2, 8.2, 9.2_

  - [x] 3.3 Write property test: Input contract validation correctness (Property 3)
    - **Property 3: Input contract validation correctness**
    - Generate random contract structs with valid/invalid fields, verify ValidateInput returns no errors for valid inputs and at least one error for invalid inputs
    - **Validates: Requirements 1.3, 1.4, 3.1, 6.1, 8.2, 9.2**

  - [x] 3.4 Write property test: Output contract validation correctness (Property 4)
    - **Property 4: Output contract validation correctness**
    - Generate random output structs with valid/invalid fields, verify ValidateOutput returns no errors for valid outputs and at least one error for invalid outputs
    - **Validates: Requirements 1.5, 1.6, 3.2, 3.4, 6.2**

- [x] 4. Implement envelope registry (`internal/envelope/registry.go`)
  - [x] 4.1 Implement Registry with Lookup and Register
    - `Registry` struct with `defs map[string]*EnvelopeDef`
    - `Lookup(role)` returns `*EnvelopeDef` or error for unregistered roles
    - `Register(def)` adds/updates a role definition
    - `NewDefaultRegistry()` returns registry with all built-in roles and default budgets from Requirement 2.7
    - _Requirements: 1.7, 2.7_

  - [x] 4.2 Write property test: Registry lookup correctness (Property 5)
    - **Property 5: Registry lookup correctness**
    - Generate random role names, register a subset, verify Lookup returns correct def for registered roles and error for unregistered
    - **Validates: Requirements 1.7**

- [x] 5. Implement serialization round-trip support
  - [x] 5.1 Write property test: Serialization round-trip (Property 19)
    - **Property 19: Serialization round-trip**
    - Generate random instances of Envelope, Transition, PolecatInput, PolecatOutput, RefineryInput, RefineryOutput, ReviewResult, TickReport, WitnessHealthReport, DeaconPatrolReport — marshal to JSON and unmarshal back, verify equality
    - **Validates: Requirements 1.8, 14.1, 14.2, 14.3, 14.4**

- [x] 6. Checkpoint — Envelope framework
  - Ensure all tests pass, ask the user if questions arise.

- [x] 7. Implement metrics store and aggregator
  - [x] 7.1 Implement SQLite time-series store (`internal/metrics/store.go`)
    - Create `metrics` table with schema from design (id, timestamp, category, metric_name, value, labels)
    - Create indexes on timestamp and (category, metric_name)
    - Implement `Write(timestamp, category, name, value, labels)` and `Query(name, from, to)` and `Latest()` methods
    - Implement 30-day retention pruning on each write
    - Use `modernc.org/sqlite` (pure Go, no CGo)
    - Store location: `~/gt/.runtime/metrics.db`
    - _Requirements: 12.5_

  - [x] 7.2 Implement metric types (`internal/metrics/types.go`)
    - Define `MetricPoint`, `MetricSnapshot`, `MetricsSummary` structs
    - Define category constants: throughput, quality, cost, health
    - Define metric name constants for all metrics from Requirements 12.1–12.4
    - _Requirements: 12.1, 12.2, 12.3, 12.4_

  - [x] 7.3 Implement metrics aggregator (`internal/metrics/aggregator.go`)
    - `Aggregator` struct with SQLite store, town root, Dolt stores
    - `Tick(ctx)` computes all four metric categories and writes to store; must complete within 10s (context timeout)
    - Throughput: beads closed/hour, convoys landed/day, mean time to close
    - Quality: review pass rate, cycle count distribution, merge conflict rate
    - Cost: tokens/bead, $/convoy, cost/role/day
    - Health: polecat completion rate, agent uptime %, Dolt query latency p50/p95, escalation rate, stranded convoy count
    - _Requirements: 12.1, 12.2, 12.3, 12.4, 12.6_

  - [x] 7.4 Write property test: Metrics computation correctness (Property 17)
    - **Property 17: Metrics computation correctness**
    - Generate random event sets (close events, token counts, review results), verify arithmetic: throughput = count/hours, pass_rate = approvals/total, tokens_per_bead = total_tokens/beads
    - **Validates: Requirements 12.1, 12.2, 12.3, 12.4**

  - [x] 7.5 Write property test: Metrics store round-trip and retention (Property 18)
    - **Property 18: Metrics store round-trip and retention**
    - Generate random metric values, write to store, read back and verify equality; write metrics with timestamps >30 days old, verify they are pruned
    - **Validates: Requirements 12.5**

- [x] 8. Checkpoint — Metrics system
  - Ensure all tests pass, ask the user if questions arise.

- [x] 9. Implement review pipeline types and stages
  - [x] 9.1 Implement review result types (`internal/review/result.go`)
    - Define `Verdict` (APPROVE, REQUEST_CHANGES), `Finding`, `ReviewResult`, `PipelineResult` structs per design
    - _Requirements: 8.3, 9.3, 10.8_

  - [x] 9.2 Implement Stage interface and static analysis stage (`internal/review/stage.go`)
    - Define `Stage` interface with `Name()` and `Run(ctx, StageInput)` methods
    - Define `StageInput` struct (diff, branch, issue_id, rig_name, context, work_dir)
    - Implement `StaticAnalysisStage` that runs lint/test/typecheck commands in the polecat worktree
    - Return APPROVE if all pass, REQUEST_CHANGES with findings if any fail
    - Implement configurable timeout (default 5 min); on timeout produce REQUEST_CHANGES with timeout finding
    - _Requirements: 11.1, 11.2, 11.3, 11.4, 11.5_

  - [x] 9.3 Write property test: Static analysis verdict correctness (Property 16)
    - **Property 16: Static analysis verdict correctness**
    - Generate random check results (pass/fail booleans), verify APPROVE when all pass, REQUEST_CHANGES with findings when any fail
    - **Validates: Requirements 11.2, 11.3**

  - [x] 9.4 Implement LLM reviewer stages (`internal/review/reviewer.go`)
    - Implement `LLMReviewerStage` wrapping LLM calls inside an envelope for budget/timeout
    - Security reviewer: checks for hardcoded secrets, SQL injection, command injection, path traversal, insecure crypto, dependency vulnerabilities
    - Quality reviewer: checks naming conventions, error handling, test coverage gaps, complexity, API contract violations, documentation gaps
    - Parse structured JSON response into ReviewResult
    - _Requirements: 8.1, 8.3, 8.5, 8.6, 9.1, 9.3, 9.5, 9.6_

  - [x] 9.5 Write property test: REQUEST_CHANGES requires findings (Property 12)
    - **Property 12: REQUEST_CHANGES requires findings**
    - Generate random ReviewResults with REQUEST_CHANGES verdict, verify findings list is non-empty and every finding has non-empty file_path and description
    - **Validates: Requirements 8.4, 9.4**

- [x] 10. Implement review pipeline orchestrator
  - [x] 10.1 Implement pipeline orchestrator (`internal/review/pipeline.go`)
    - `Pipeline` struct with ordered stages and max_cycles config
    - `Run(ctx, StageInput)` executes stages in order; returns on first REQUEST_CHANGES or after all APPROVE
    - Track cycle_count; on REQUEST_CHANGES increment cycle and send typed feedback to polecat
    - When cycle_count >= max_cycles, escalate to human review instead of sending feedback
    - _Requirements: 10.1, 10.2, 10.3, 10.4, 10.5_

  - [x] 10.2 Implement per-rig pipeline configuration (`internal/review/config.go`)
    - `PipelineConfig` struct (enabled, stages, max_cycles, lint_cmd, test_cmd, typecheck_cmd, static_timeout)
    - `LoadConfig(workDir, rigName)` reads from rig `config.json` under `review_pipeline` key
    - Rigs without config return nil (skip pipeline — backward-compatible)
    - _Requirements: 10.6, 10.7_

  - [x] 10.3 Write property test: Pipeline stage ordering (Property 13)
    - **Property 13: Pipeline stage ordering**
    - Generate random stage configs with all-APPROVE results, verify stage_results order matches configured order and final_verdict is APPROVE
    - **Validates: Requirements 10.1, 10.2, 10.5**

  - [x] 10.4 Write property test: Review cycle enforcement (Property 14)
    - **Property 14: Review cycle enforcement**
    - Generate random cycle counts and max_cycles, verify each REQUEST_CHANGES increments cycle_count and escalation occurs at max_cycles
    - **Validates: Requirements 10.3, 10.4**

  - [x] 10.5 Write property test: Pipeline results recorded on bead (Property 15)
    - **Property 15: Pipeline results recorded on bead**
    - Generate random PipelineResults, verify recorded cycle_count and per-stage verdicts match actual values
    - **Validates: Requirements 10.8**

- [x] 11. Checkpoint — Review pipeline
  - Ensure all tests pass, ask the user if questions arise.

- [x] 12. Integrate envelope with Polecat dispatch and completion
  - [x] 12.1 Modify `internal/cmd/sling.go` — wrap polecat dispatch with envelope
    - After parsing args, create envelope via registry, transition INITIALIZING→VALIDATING_INPUT→DISPATCHED
    - Validate `PolecatInput` before existing spawn logic
    - On validation failure: transition to FAILED, log errors, abort with clear message
    - Skip envelope logic when rig has no envelope config (legacy mode)
    - Store envelope state in agent bead metadata JSON
    - _Requirements: 1.3, 1.4, 3.1, 3.5, 15.1, 15.4_

  - [x] 12.2 Modify `internal/cmd/done.go` — wrap polecat completion with envelope
    - Before sending POLECAT_DONE mail, transition RUNNING→VALIDATING_OUTPUT
    - Validate `PolecatOutput` (branch, files_changed, test_results, status)
    - On validation failure: transition to FAILED, log missing fields, block POLECAT_DONE mail
    - On success: transition to COMPLETED, proceed with existing flow
    - Skip envelope logic when rig has no envelope config (legacy mode)
    - _Requirements: 1.5, 1.6, 3.2, 3.3, 3.4, 3.5, 15.1, 15.4_

- [x] 13. Integrate review pipeline with Witness handlers
  - [x] 13.1 Modify `internal/witness/handlers.go` — intercept `handlePolecatDonePendingMR`
    - Load pipeline config for the rig; if nil or disabled, skip pipeline (existing flow)
    - Get diff for branch, build `StageInput`, run `Pipeline.Run()`
    - On pipeline error: log and fall through to merge (fail-open)
    - On REQUEST_CHANGES: send typed feedback to polecat, do NOT proceed to refinery
    - On APPROVE: record results on bead metadata, continue to refinery MERGE_READY
    - _Requirements: 10.1, 10.2, 10.3, 10.5, 10.7_

- [x] 14. Implement Witness envelope
  - [x] 14.1 Add Witness health check envelope and typed report
    - Define `WitnessHealthReport` struct (polecat_count, working_count, idle_count, stalled_count, zombie_count, actions_taken)
    - Wrap patrol cycle: deterministic health checks run without LLM; LLM invoked only for triage (nudge vs recycle vs escalate)
    - Classify polecats: no session + active hook = zombie; session + no activity > threshold = stalled
    - Produce typed health report on each patrol
    - _Requirements: 5.1, 5.2, 5.3, 5.4, 5.5_

  - [x] 14.2 Write property test: Polecat health classification (Property 10)
    - **Property 10: Polecat health classification**
    - Generate random polecat states (session alive/dead, hook active/inactive, activity time), verify correct classification as zombie/stalled/working/idle and mutual exclusivity
    - **Validates: Requirements 5.2, 5.3**

  - [x] 14.3 Write property test: Witness health report count invariant (Property 11)
    - **Property 11: Witness health report count invariant**
    - Generate random count distributions, verify polecat_count == working + idle + stalled + zombie
    - **Validates: Requirements 5.5**

- [x] 15. Implement Refinery envelope integration
  - [x] 15.1 Wrap Refinery merge handling with envelope
    - Validate `RefineryInput` before merge attempt
    - Validate `RefineryOutput` before sending MERGED/MERGE_FAILED/REWORK_REQUEST mail
    - Skip when rig has no envelope config
    - _Requirements: 6.1, 6.2, 6.3, 6.4, 15.4_

- [x] 16. Implement Deacon envelope integration
  - [x] 16.1 Wrap Deacon patrol with envelope
    - Define `DeaconPatrolReport` struct (checks_performed, issues_detected, actions_taken, escalations_created)
    - Deterministic patrol checks: Dolt health, session liveness, convoy status, Dog completion
    - LLM invoked only for escalation triage (severity classification and routing)
    - Deterministic recovery for non-triage issues (dead session, Dolt timeout)
    - _Requirements: 7.1, 7.2, 7.3, 7.4_

- [x] 17. Checkpoint — Per-role envelope integration
  - Ensure all tests pass, ask the user if questions arise.

- [x] 18. Implement Mayor deterministic tick
  - [x] 18.1 Implement MayorTick and TickReport (`internal/envelope/mayor_tick.go`)
    - `MayorTick` struct with configurable cadence (default 5 min), aggregator reference, registry reference
    - `Run(ctx)` executes one tick: compute metrics, check convoys, check escalations, check agent health
    - Invoke LLM only for judgment calls (priority conflicts, reassignment, decomposition)
    - Produce typed `TickReport` with metrics summary, convoy statuses, escalation count, agent health, LLM decisions, duration
    - _Requirements: 4.1, 4.2, 4.3, 4.4, 4.5, 4.6, 4.7_

  - [x] 18.2 Integrate Mayor tick as daemon goroutine (`internal/daemon/daemon.go`)
    - Start MayorTick goroutine alongside existing ConvoyManager in daemon `Run()`
    - Context-cancellable; stops on daemon shutdown
    - Backward-compatible with existing `gt mayor attach` interface
    - _Requirements: 4.1, 4.8_

  - [x] 18.3 Write property test: Tick report completeness (Property 9)
    - **Property 9: Tick report completeness**
    - Generate random sets of open convoys, pending escalations, and agent states; verify TickReport contains non-nil metrics, convoy statuses covering all convoys, correct escalation count, and agent health covering all agents
    - **Validates: Requirements 4.2, 4.3, 4.4, 4.5, 4.7**

- [x] 19. Integrate metrics aggregator with daemon heartbeat
  - [x] 19.1 Add metrics aggregator as daemon heartbeat step 16 (`internal/daemon/daemon.go`)
    - Initialize `Aggregator` with SQLite store at `~/gt/.runtime/metrics.db`
    - Run `Aggregator.Tick(ctx)` after log rotation (step 15) with 10-second context timeout
    - Log errors but do not fail the heartbeat on metrics errors
    - _Requirements: 12.5, 12.6_

- [x] 20. Implement metrics dashboard
  - [x] 20.1 Add metrics HTTP handler (`internal/web/metrics.go`)
    - `GET /metrics/latest` — JSON of current metric values for all categories
    - `GET /metrics/history?name=...&from=...&to=...` — time-series data for a specific metric
    - `GET /metrics` — HTML dashboard page with embedded JavaScript charts
    - Auto-refresh every 10 seconds via polling
    - Display per-agent-role cost breakdowns and review pipeline pass rate / cycle distribution
    - _Requirements: 13.1, 13.2, 13.3, 13.4, 13.5, 13.6_

  - [x] 20.2 Wire metrics routes into existing `gt dashboard` web server
    - Register `/metrics`, `/metrics/latest`, `/metrics/history` routes
    - Pass aggregator reference to MetricsHandler
    - Existing dashboard routes unchanged
    - _Requirements: 13.1_

- [x] 21. Final checkpoint — Full integration
  - Ensure all tests pass, ask the user if questions arise.
  - Verify `make build` succeeds
  - Verify `go test ./...` passes
  - Verify backward compatibility: rigs without envelope config operate in legacy mode with no behavior change

## Notes

- Tasks marked with `*` are optional and can be skipped for faster MVP
- Each task references specific requirements for traceability
- Property tests use `github.com/flyingmutant/rapid` and reference design property numbers
- Checkpoints ensure incremental validation at natural break points
- All new code is on the `feature/agent-envelopes` branch
- Envelope state is stored in existing bead `metadata` JSON field — no Dolt schema changes
- The review pipeline fails open: infrastructure errors proceed to merge queue, only REQUEST_CHANGES verdicts block
