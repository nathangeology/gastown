# Requirements Document

## Introduction

Gas Town currently trusts LLM agents with too much unstructured autonomy. Coordination between agents (Mayor, Witness, Refinery, Deacon, Polecats) relies on free-text mail, LLM attention spans, and opt-in OTel instrumentation that nobody dashboards. Work flows from polecat to merge queue with zero adversarial review.

This feature introduces deterministic "envelopes" — Go-implemented state machine wrappers around each agent role — a multi-stage review pipeline between polecat completion and merge, a metrics aggregation system with real-time dashboarding, and a deterministic Mayor scheduler. The envelopes constrain agent lifecycle, enforce typed I/O contracts, budgets, and timeouts while letting the LLM handle fuzzy judgment work inside the deterministic boundary.

## Glossary

- **Envelope**: A Go-implemented state machine wrapper around an agent role that manages lifecycle, typed I/O validation, budget enforcement, timeouts, retry policy, and escalation behavior. The LLM operates inside the envelope; the envelope is deterministic.
- **Envelope_Registry**: A central registry that maps agent role names to their Envelope definitions, providing lookup and validation at dispatch time.
- **Input_Contract**: A Go struct defining the typed, validated inputs an Envelope accepts before dispatching work to the LLM. Validated at dispatch time using JSON Schema or Go struct tags.
- **Output_Contract**: A Go struct defining the typed, validated outputs an Envelope expects from the LLM upon completion. Validated at completion time.
- **Budget**: A hard resource limit enforced by an Envelope, comprising a maximum token count (max_tokens) and a maximum wall-clock duration (max_wall_time).
- **Retry_Policy**: A per-Envelope configuration specifying the maximum number of retries and backoff strategy when the LLM fails or times out within the envelope boundary.
- **Review_Pipeline**: A configurable sequence of review stages executed between polecat completion and merge queue submission. Each stage produces a typed ReviewResult.
- **Review_Stage**: A single step in the Review_Pipeline (e.g., static analysis, security review, quality review). Each stage is either deterministic or LLM-backed with its own Envelope.
- **ReviewResult**: A typed Go struct produced by each Review_Stage, containing a verdict (APPROVE or REQUEST_CHANGES), a list of findings, and optional feedback text.
- **Review_Cycle**: One round-trip of polecat receiving REQUEST_CHANGES feedback and resubmitting. Bounded by a configurable max_cycles limit.
- **Metrics_Aggregator**: A daemon-resident component that computes throughput, quality, cost, and health metrics on each daemon heartbeat tick, writing results to a time-series store.
- **Metrics_Dashboard**: A web-based real-time and historical dashboard served by `gt dashboard` that displays metrics computed by the Metrics_Aggregator.
- **Mayor_Tick**: A single execution of the Mayor's deterministic scheduler loop, running on a configurable cadence (default 5 minutes).
- **Tick_Report**: A typed Go struct produced by each Mayor_Tick summarizing computed metrics, convoy status, stranded work, escalations, and agent health.
- **Polecat_Envelope**: The Envelope wrapping the Polecat worker role, with Input_Contract (bead, formula, rig) and Output_Contract (branch, files changed, test results, status).
- **Mayor_Envelope**: The Envelope wrapping the Mayor coordinator role, operating on a deterministic tick cadence with LLM invoked only for judgment calls.
- **Witness_Envelope**: The Envelope wrapping the Witness monitor role, with deterministic health checks and LLM for triage decisions only.
- **Refinery_Envelope**: The Envelope wrapping the Refinery merge queue role, formalizing its existing mostly-deterministic behavior.
- **Deacon_Envelope**: The Envelope wrapping the Deacon daemon supervisor role, with deterministic patrol and LLM for escalation triage only.
- **Security_Reviewer**: A new LLM-backed agent role with its own Envelope that reads diffs and checks for security issues, producing a typed ReviewResult.
- **Quality_Reviewer**: A new LLM-backed agent role with its own Envelope that reads diffs and context, checks design and code quality, producing a typed ReviewResult.
- **Rig_Config**: The per-rig configuration that controls which Review_Pipeline stages are enabled and their parameters (e.g., max_cycles, stage list).
- **Gas_Town_System**: The overall Gas Town multi-agent orchestration system.
- **Polecat**: A worker agent with persistent identity but ephemeral sessions, as defined in the existing Gas Town architecture.
- **Mayor**: The global coordinator agent operating from the town level.
- **Witness**: The per-rig polecat lifecycle manager agent.
- **Refinery**: The per-rig merge queue processor agent.
- **Deacon**: The background supervisor daemon agent.

## Requirements

### Requirement 1: Envelope State Machine Framework

**User Story:** As a Gas Town operator, I want every agent role wrapped in a deterministic state machine envelope, so that agent lifecycle, I/O contracts, budgets, and timeouts are enforced by Go code rather than LLM compliance.

#### Acceptance Criteria

1. THE Envelope SHALL define a state machine with states: INITIALIZING, VALIDATING_INPUT, DISPATCHED, RUNNING, VALIDATING_OUTPUT, COMPLETED, FAILED, TIMED_OUT, RETRYING, and ESCALATED.
2. WHEN an Envelope transitions between states, THE Envelope SHALL emit a structured state-change event containing the envelope ID, role name, previous state, new state, and timestamp.
3. THE Envelope SHALL validate the Input_Contract against the role's typed schema before transitioning from VALIDATING_INPUT to DISPATCHED.
4. IF the Input_Contract validation fails, THEN THE Envelope SHALL transition to FAILED and record the validation errors.
5. THE Envelope SHALL validate the Output_Contract against the role's typed schema before transitioning from VALIDATING_OUTPUT to COMPLETED.
6. IF the Output_Contract validation fails, THEN THE Envelope SHALL transition to FAILED and record the validation errors.
7. THE Envelope_Registry SHALL provide lookup of Envelope definitions by role name, returning an error for unregistered roles.
8. FOR ALL Envelope state transitions, serializing the Envelope state to JSON and deserializing it back SHALL produce an equivalent Envelope state (round-trip property).

### Requirement 2: Budget and Timeout Enforcement

**User Story:** As a Gas Town operator, I want hard budget and timeout limits enforced per agent invocation, so that runaway LLM sessions cannot consume unbounded resources.

#### Acceptance Criteria

1. THE Envelope SHALL enforce a max_wall_time limit, measured from the DISPATCHED state transition.
2. WHEN the max_wall_time elapses while the Envelope is in RUNNING state, THE Envelope SHALL transition to TIMED_OUT.
3. THE Envelope SHALL track cumulative token usage reported by the LLM session.
4. WHEN cumulative token usage exceeds the Budget max_tokens limit, THE Envelope SHALL transition to TIMED_OUT.
5. WHILE the Envelope is in TIMED_OUT state, THE Envelope SHALL execute the configured Retry_Policy before transitioning to ESCALATED.
6. IF the Retry_Policy maximum retries are exhausted, THEN THE Envelope SHALL transition to ESCALATED and create an escalation bead with severity HIGH.
7. THE Budget SHALL be configurable per role via the Envelope_Registry with defaults: Polecat (200k tokens, 30 min), Security_Reviewer (50k tokens, 10 min), Quality_Reviewer (50k tokens, 10 min), Mayor_Tick (20k tokens, 5 min), Witness health check (10k tokens, 2 min), Deacon patrol (10k tokens, 2 min).

### Requirement 3: Polecat Envelope

**User Story:** As a Gas Town operator, I want the Polecat worker role wrapped in a typed envelope, so that every polecat invocation has validated inputs, validated outputs, and enforced resource limits.

#### Acceptance Criteria

1. THE Polecat_Envelope Input_Contract SHALL require: a bead ID (non-empty string matching the bead ID format), a formula name (non-empty string referencing a valid formula), and a rig name (non-empty string referencing a registered rig).
2. THE Polecat_Envelope Output_Contract SHALL require: a branch name (non-empty string), a list of files changed (string array), test results (pass count, fail count, skip count as integers), and a status field (one of: COMPLETED, ESCALATED, DEFERRED).
3. WHEN a polecat completes work via `gt done`, THE Polecat_Envelope SHALL validate the Output_Contract before allowing the POLECAT_DONE mail to be sent.
4. IF the polecat Output_Contract is missing required fields, THEN THE Polecat_Envelope SHALL transition to FAILED and log the missing fields.
5. THE Polecat_Envelope SHALL be backward-compatible with the existing `gt sling` and `gt done` command interfaces.

### Requirement 4: Mayor Deterministic Scheduler

**User Story:** As a Gas Town operator, I want the Mayor to operate on a deterministic tick cadence rather than relying on LLM attention, so that orchestration is reliable and predictable.

#### Acceptance Criteria

1. THE Mayor_Envelope SHALL execute a Mayor_Tick on a configurable cadence, with a default of 5 minutes.
2. WHEN a Mayor_Tick executes, THE Mayor_Envelope SHALL compute current metrics from the Metrics_Aggregator.
3. WHEN a Mayor_Tick executes, THE Mayor_Envelope SHALL check all open convoys for completion status and stranded work.
4. WHEN a Mayor_Tick executes, THE Mayor_Envelope SHALL check for pending escalations.
5. WHEN a Mayor_Tick executes, THE Mayor_Envelope SHALL check agent health across all rigs.
6. THE Mayor_Envelope SHALL invoke the LLM only when a Mayor_Tick identifies a condition requiring judgment: priority conflicts between convoys, polecat reassignment decisions, or work decomposition decisions.
7. WHEN a Mayor_Tick completes, THE Mayor_Envelope SHALL produce a typed Tick_Report containing: metrics summary, convoy statuses, escalation count, agent health summary, and any LLM decisions made.
8. THE Mayor_Envelope SHALL be backward-compatible with the existing `gt mayor attach` command interface.

### Requirement 5: Witness Envelope

**User Story:** As a Gas Town operator, I want the Witness monitor wrapped in a deterministic envelope, so that polecat health checks happen reliably on schedule rather than depending on LLM patrol attention.

#### Acceptance Criteria

1. THE Witness_Envelope SHALL execute deterministic health checks for all polecats in its rig on each patrol cycle.
2. WHEN a health check detects a polecat with no session activity for a configurable threshold (default 5 minutes), THE Witness_Envelope SHALL classify the polecat as stalled.
3. WHEN a health check detects a polecat with a dead tmux session and an active hook, THE Witness_Envelope SHALL classify the polecat as zombie.
4. THE Witness_Envelope SHALL invoke the LLM only for triage decisions: determining whether a stalled polecat should be nudged, recycled, or escalated.
5. THE Witness_Envelope SHALL produce a typed health report containing: polecat count, working count, idle count, stalled count, zombie count, and actions taken.

### Requirement 6: Refinery Envelope

**User Story:** As a Gas Town operator, I want the Refinery merge queue formalized in an envelope, so that its mostly-deterministic behavior has typed contracts and budget limits.

#### Acceptance Criteria

1. THE Refinery_Envelope Input_Contract SHALL require: a branch name, an issue ID, a polecat name, and a rig name.
2. THE Refinery_Envelope Output_Contract SHALL require: a merge status (one of: MERGED, FAILED, CONFLICT), a merge commit SHA (when status is MERGED), and an error description (when status is FAILED or CONFLICT).
3. WHEN the Refinery processes a merge request, THE Refinery_Envelope SHALL validate the Input_Contract before beginning the merge attempt.
4. WHEN the Refinery completes a merge attempt, THE Refinery_Envelope SHALL validate the Output_Contract before sending the result mail (MERGED, MERGE_FAILED, or REWORK_REQUEST).

### Requirement 7: Deacon Envelope

**User Story:** As a Gas Town operator, I want the Deacon daemon supervisor wrapped in a deterministic envelope, so that system patrol happens reliably with LLM invoked only for escalation triage.

#### Acceptance Criteria

1. THE Deacon_Envelope SHALL execute deterministic patrol checks on each daemon heartbeat: Dolt server health, agent session liveness, convoy status, and Dog task completion.
2. THE Deacon_Envelope SHALL invoke the LLM only for escalation triage decisions: determining severity classification and routing for detected issues.
3. WHEN a patrol check detects an issue that does not require LLM triage (e.g., dead session, Dolt timeout), THE Deacon_Envelope SHALL execute the recovery action deterministically without LLM invocation.
4. THE Deacon_Envelope SHALL produce a typed patrol report containing: checks performed, issues detected, actions taken, and escalations created.

### Requirement 8: Security Reviewer Agent

**User Story:** As a Gas Town operator, I want a dedicated Security Reviewer agent that adversarially reviews diffs for security issues, so that security vulnerabilities are caught before code reaches the merge queue.

#### Acceptance Criteria

1. THE Security_Reviewer SHALL be a new agent role with its own Envelope, registered in the Envelope_Registry.
2. THE Security_Reviewer Input_Contract SHALL require: a diff (unified diff format string), a branch name, an issue ID, and a rig name.
3. THE Security_Reviewer Output_Contract SHALL be a ReviewResult containing: a verdict (APPROVE or REQUEST_CHANGES), a list of findings (each with severity, file path, line range, and description), and optional feedback text.
4. WHEN the Security_Reviewer produces a REQUEST_CHANGES verdict, THE Security_Reviewer SHALL include at least one finding with a specific file path and description.
5. THE Security_Reviewer SHALL check for: hardcoded secrets, SQL injection patterns, command injection patterns, path traversal, insecure cryptographic usage, and dependency vulnerabilities in changed files.
6. THE Security_Reviewer SHALL operate within its Envelope Budget (default 50k tokens, 10 min wall time).

### Requirement 9: Quality Reviewer Agent

**User Story:** As a Gas Town operator, I want a dedicated Quality Reviewer agent that adversarially reviews diffs for design and code quality issues, so that code quality is maintained before merge.

#### Acceptance Criteria

1. THE Quality_Reviewer SHALL be a new agent role with its own Envelope, registered in the Envelope_Registry.
2. THE Quality_Reviewer Input_Contract SHALL require: a diff (unified diff format string), a branch name, an issue ID, a rig name, and context (relevant existing code or design docs as a string).
3. THE Quality_Reviewer Output_Contract SHALL be a ReviewResult containing: a verdict (APPROVE or REQUEST_CHANGES), a list of findings (each with category, file path, line range, and description), and optional feedback text.
4. WHEN the Quality_Reviewer produces a REQUEST_CHANGES verdict, THE Quality_Reviewer SHALL include at least one finding with a specific file path and description.
5. THE Quality_Reviewer SHALL check for: naming conventions, error handling patterns, test coverage gaps, unnecessary complexity, API contract violations, and documentation gaps.
6. THE Quality_Reviewer SHALL operate within its Envelope Budget (default 50k tokens, 10 min wall time).

### Requirement 10: Review Pipeline

**User Story:** As a Gas Town operator, I want a configurable review pipeline between polecat completion and merge queue, so that work is adversarially reviewed for correctness, security, and quality before merging.

#### Acceptance Criteria

1. THE Review_Pipeline SHALL execute stages in order: Stage 1 (static analysis — deterministic), Stage 2 (Security_Reviewer — LLM with Envelope), Stage 3 (Quality_Reviewer — LLM with Envelope).
2. WHEN a Review_Stage produces an APPROVE verdict, THE Review_Pipeline SHALL advance to the next stage.
3. WHEN a Review_Stage produces a REQUEST_CHANGES verdict, THE Review_Pipeline SHALL send typed feedback to the originating polecat and increment the Review_Cycle counter.
4. WHEN the Review_Cycle counter reaches the configured max_cycles limit (default 2), THE Review_Pipeline SHALL escalate to human review instead of sending further feedback to the polecat.
5. WHEN all Review_Stages produce APPROVE verdicts, THE Review_Pipeline SHALL submit the work to the Refinery merge queue.
6. THE Review_Pipeline SHALL be configurable per rig via Rig_Config: high-stakes rigs enable all stages, prototype rigs skip review stages.
7. WHERE a rig has no Review_Pipeline configuration, THE Gas_Town_System SHALL skip the Review_Pipeline and submit directly to the merge queue (backward-compatible default).
8. THE Review_Pipeline SHALL record the total number of Review_Cycles and the verdict of each Review_Stage as structured data on the bead.

### Requirement 11: Static Analysis Review Stage

**User Story:** As a Gas Town operator, I want the first review stage to run deterministic static analysis checks, so that obvious issues are caught without LLM cost.

#### Acceptance Criteria

1. THE static analysis Review_Stage SHALL execute lint, test, and type-check commands as configured per rig.
2. WHEN all static analysis checks pass, THE static analysis Review_Stage SHALL produce a ReviewResult with verdict APPROVE.
3. WHEN any static analysis check fails, THE static analysis Review_Stage SHALL produce a ReviewResult with verdict REQUEST_CHANGES and include the failing check output as findings.
4. THE static analysis Review_Stage SHALL execute within a configurable timeout (default 5 minutes).
5. IF the static analysis timeout elapses, THEN THE static analysis Review_Stage SHALL produce a ReviewResult with verdict REQUEST_CHANGES and a finding describing the timeout.

### Requirement 12: Metrics Aggregator

**User Story:** As a Gas Town operator, I want deterministic metrics computed on every daemon heartbeat, so that I have reliable throughput, quality, cost, and health signals without depending on opt-in OTel.

#### Acceptance Criteria

1. THE Metrics_Aggregator SHALL compute throughput metrics on each daemon heartbeat: beads closed per hour, convoys landed per day, and mean time to close a bead.
2. THE Metrics_Aggregator SHALL compute quality metrics on each daemon heartbeat: review pass rate (percentage of first-pass approvals), Review_Cycle count distribution, and merge conflict rate.
3. THE Metrics_Aggregator SHALL compute cost metrics on each daemon heartbeat: tokens consumed per bead, estimated dollars per convoy, and cost per agent role per day.
4. THE Metrics_Aggregator SHALL compute health metrics on each daemon heartbeat: polecat completion rate, agent uptime percentage, Dolt query latency (p50, p95), escalation rate, and stranded convoy count.
5. THE Metrics_Aggregator SHALL write computed metrics to a local time-series store with timestamps, retaining at least 30 days of historical data.
6. THE Metrics_Aggregator SHALL complete metric computation within 10 seconds per heartbeat tick.

### Requirement 13: Metrics Dashboard

**User Story:** As a Gas Town operator, I want a real-time web dashboard showing throughput, quality, cost, and health metrics with historical trends, so that I can monitor the system without querying raw data.

#### Acceptance Criteria

1. THE Metrics_Dashboard SHALL be served by the existing `gt dashboard` web server.
2. THE Metrics_Dashboard SHALL display real-time values for all four metric categories: throughput, quality, cost, and health.
3. THE Metrics_Dashboard SHALL display historical trend charts for each metric over configurable time ranges (1 hour, 24 hours, 7 days, 30 days).
4. WHEN the Metrics_Aggregator writes new metric values, THE Metrics_Dashboard SHALL reflect the updated values within 10 seconds.
5. THE Metrics_Dashboard SHALL display per-agent-role cost breakdowns.
6. THE Metrics_Dashboard SHALL display the current Review_Pipeline pass rate and cycle count distribution.

### Requirement 14: ReviewResult Serialization Round-Trip

**User Story:** As a developer, I want ReviewResult structs to serialize and deserialize correctly, so that review data is not corrupted when stored on beads or transmitted between agents.

#### Acceptance Criteria

1. FOR ALL valid ReviewResult values, serializing to JSON and deserializing back SHALL produce an equivalent ReviewResult (round-trip property).
2. FOR ALL valid Envelope state values, serializing to JSON and deserializing back SHALL produce an equivalent Envelope state (round-trip property).
3. FOR ALL valid Tick_Report values, serializing to JSON and deserializing back SHALL produce an equivalent Tick_Report (round-trip property).
4. FOR ALL valid Input_Contract and Output_Contract values for each role, serializing to JSON and deserializing back SHALL produce equivalent contract values (round-trip property).

### Requirement 15: Backward Compatibility

**User Story:** As a Gas Town operator, I want the envelope system to be backward-compatible with existing commands and infrastructure, so that existing workflows continue to work during incremental adoption.

#### Acceptance Criteria

1. THE Gas_Town_System SHALL maintain backward compatibility with the existing `gt sling`, `gt done`, and `gt convoy` command interfaces.
2. THE Gas_Town_System SHALL maintain backward compatibility with the existing tmux-based session management.
3. THE Gas_Town_System SHALL maintain backward compatibility with the existing beads, convoy, and formula infrastructure.
4. WHERE a rig has no Envelope configuration, THE Gas_Town_System SHALL operate in legacy mode without envelope enforcement.
5. THE Gas_Town_System SHALL support incremental adoption: individual rigs can enable envelopes independently.
6. THE Gas_Town_System SHALL be built on a separate git branch from the main Gas Town codebase.
