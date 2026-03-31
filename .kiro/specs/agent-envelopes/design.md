# Design Document: Agent Envelopes

## Overview

Agent Envelopes introduce deterministic Go-implemented state machine wrappers around each Gas Town agent role. Today, agent lifecycle, I/O validation, budgets, and timeouts rely on LLM compliance and free-text mail. Envelopes move these concerns into compiled Go code that the LLM cannot bypass.

The design adds four subsystems:

1. **Envelope Framework** (`internal/envelope/`) — A state machine library with typed I/O contracts, budget enforcement, retry policy, and an envelope registry. Existing agent packages (`polecat`, `witness`, `refinery`, `daemon/deacon`) adopt envelopes incrementally by wrapping their dispatch/completion paths.

2. **Review Pipeline** (`internal/review/`) — A configurable multi-stage pipeline inserted between polecat completion (`gt done`) and merge queue submission. Stages include deterministic static analysis and two new short-lived LLM reviewer agents (Security_Reviewer, Quality_Reviewer). The pipeline intercepts the existing `handlePolecatDonePendingMR` flow in `internal/witness/handlers.go`.

3. **Metrics Aggregator** (`internal/metrics/`) — A daemon-resident component that computes throughput, quality, cost, and health metrics on each heartbeat tick (new step 16, after log rotation at step 15). Writes to a local SQLite time-series store. The existing `gt dashboard` web server (`internal/web/`) gains a metrics page.

4. **Mayor Deterministic Tick** — A goroutine in the daemon that runs the Mayor's orchestration logic on a 5-minute cadence, invoking the LLM only for judgment calls. Produces typed `TickReport` structs.

### Design Principles

- **Wrap, don't rewrite**: Envelopes wrap existing code paths. `gt sling` still spawns polecats; `gt done` still pushes branches. The envelope validates inputs before dispatch and outputs after completion.
- **Incremental adoption**: Rigs without envelope config operate in legacy mode. Individual rigs opt in via `Rig_Config`.
- **Deterministic boundary**: Go code handles lifecycle, validation, budgets, timeouts. The LLM handles fuzzy judgment inside that boundary.
- **No new infrastructure dependencies**: SQLite for metrics (stdlib `database/sql` + `modernc.org/sqlite`, pure Go). No new servers.


## Architecture

### System Context

```mermaid
graph TB
    subgraph "Existing Gas Town"
        CLI["gt CLI (cmd/)"]
        Daemon["Daemon (heartbeat)"]
        Polecat["Polecat Manager"]
        Witness["Witness Handlers"]
        Refinery["Refinery Engineer"]
        Deacon["Deacon Patrol"]
        Mayor["Mayor Agent"]
        Web["gt dashboard (web/)"]
        Telemetry["OTel Telemetry"]
        Dolt["Dolt SQL Server"]
    end

    subgraph "New: Envelope System"
        EnvPkg["internal/envelope/"]
        ReviewPkg["internal/review/"]
        MetricsPkg["internal/metrics/"]
        MayorTick["Mayor Tick (daemon goroutine)"]
    end

    CLI -->|"gt sling wraps"| EnvPkg
    CLI -->|"gt done wraps"| EnvPkg
    EnvPkg -->|"validates I/O"| Polecat
    EnvPkg -->|"validates I/O"| Witness
    EnvPkg -->|"validates I/O"| Refinery
    EnvPkg -->|"validates I/O"| Deacon

    Witness -->|"intercepts POLECAT_DONE"| ReviewPkg
    ReviewPkg -->|"on APPROVE"| Refinery
    ReviewPkg -->|"on REQUEST_CHANGES"| Polecat

    Daemon -->|"step 16"| MetricsPkg
    MetricsPkg -->|"reads"| Dolt
    MetricsPkg -->|"writes"| SQLite["SQLite time-series"]
    Web -->|"reads"| SQLite
    MayorTick -->|"reads"| MetricsPkg
    MayorTick -->|"checks"| Dolt
```

### Package Layout

```
internal/
├── envelope/           # NEW — Envelope state machine framework
│   ├── envelope.go     # State machine, transitions, events
│   ├── registry.go     # EnvelopeRegistry: role → EnvelopeDef lookup
│   ├── budget.go       # Budget enforcement (tokens, wall time)
│   ├── retry.go        # RetryPolicy execution
│   ├── contracts.go    # InputContract / OutputContract validation
│   └── envelope_test.go
├── review/             # NEW — Review pipeline
│   ├── pipeline.go     # Pipeline orchestrator (stage sequencing)
│   ├── stage.go        # Stage interface + static analysis stage
│   ├── reviewer.go     # Security/Quality reviewer LLM wrappers
│   ├── result.go       # ReviewResult, Finding types
│   ├── config.go       # Per-rig pipeline configuration
│   └── pipeline_test.go
├── metrics/            # NEW — Metrics aggregator
│   ├── aggregator.go   # Heartbeat-driven metric computation
│   ├── store.go        # SQLite time-series read/write
│   ├── types.go        # Metric types, MetricSnapshot
│   └── aggregator_test.go
├── cmd/
│   ├── done.go         # MODIFIED — wrap output validation
│   ├── sling.go        # MODIFIED — wrap input validation
│   └── dashboard.go    # MODIFIED — add metrics routes
├── daemon/
│   └── daemon.go       # MODIFIED — add step 16 (metrics), Mayor tick goroutine
├── witness/
│   └── handlers.go     # MODIFIED — intercept for review pipeline
└── web/
    └── metrics.go      # NEW — metrics dashboard handler
```


## Components and Interfaces

### 1. Envelope State Machine (`internal/envelope/`)

The envelope is a finite state machine that wraps every agent invocation. The LLM operates inside the RUNNING state; everything else is deterministic Go code.

#### State Machine

```mermaid
stateDiagram-v2
    [*] --> INITIALIZING
    INITIALIZING --> VALIDATING_INPUT
    VALIDATING_INPUT --> DISPATCHED : input valid
    VALIDATING_INPUT --> FAILED : input invalid
    DISPATCHED --> RUNNING
    RUNNING --> VALIDATING_OUTPUT : LLM returns
    RUNNING --> TIMED_OUT : budget/timeout exceeded
    VALIDATING_OUTPUT --> COMPLETED : output valid
    VALIDATING_OUTPUT --> FAILED : output invalid
    TIMED_OUT --> RETRYING : retries remaining
    RETRYING --> DISPATCHED
    TIMED_OUT --> ESCALATED : retries exhausted
    FAILED --> [*]
    COMPLETED --> [*]
    ESCALATED --> [*]
```

#### Core Types

```go
package envelope

import "time"

// State represents the envelope state machine states.
type State string

const (
    StateInitializing     State = "INITIALIZING"
    StateValidatingInput  State = "VALIDATING_INPUT"
    StateDispatched       State = "DISPATCHED"
    StateRunning          State = "RUNNING"
    StateValidatingOutput State = "VALIDATING_OUTPUT"
    StateCompleted        State = "COMPLETED"
    StateFailed           State = "FAILED"
    StateTimedOut         State = "TIMED_OUT"
    StateRetrying         State = "RETRYING"
    StateEscalated        State = "ESCALATED"
)

// Transition records a state change with metadata.
type Transition struct {
    EnvelopeID string    `json:"envelope_id"`
    Role       string    `json:"role"`
    From       State     `json:"from"`
    To         State     `json:"to"`
    Timestamp  time.Time `json:"timestamp"`
    Error      string    `json:"error,omitempty"`
}

// Budget defines resource limits for an envelope invocation.
type Budget struct {
    MaxTokens   int           `json:"max_tokens"`
    MaxWallTime time.Duration `json:"max_wall_time"`
}

// RetryPolicy defines retry behavior on failure/timeout.
type RetryPolicy struct {
    MaxRetries int           `json:"max_retries"`
    Backoff    time.Duration `json:"backoff"`
}

// EnvelopeDef defines the envelope configuration for a role.
type EnvelopeDef struct {
    Role        string      `json:"role"`
    Budget      Budget      `json:"budget"`
    RetryPolicy RetryPolicy `json:"retry_policy"`
    // InputSchema and OutputSchema are Go struct types
    // validated via struct tags at runtime.
}
```


#### Envelope Interface

```go
// Envelope is the runtime state machine instance.
type Envelope struct {
    ID            string       `json:"id"`
    Role          string       `json:"role"`
    State         State        `json:"state"`
    Budget        Budget       `json:"budget"`
    RetryPolicy   RetryPolicy  `json:"retry_policy"`
    TokensUsed    int          `json:"tokens_used"`
    RetryCount    int          `json:"retry_count"`
    DispatchedAt  time.Time    `json:"dispatched_at,omitempty"`
    Transitions   []Transition `json:"transitions"`
    LastError     string       `json:"last_error,omitempty"`
}

// Transition moves the envelope to a new state, recording the event.
// Returns error if the transition is invalid from the current state.
func (e *Envelope) Transition(to State) error { ... }

// CheckBudget returns true if the envelope has exceeded its budget.
func (e *Envelope) CheckBudget() bool { ... }

// RecordTokens adds token usage and checks the budget limit.
func (e *Envelope) RecordTokens(count int) (exceeded bool) { ... }

// CheckTimeout returns true if wall time has been exceeded.
func (e *Envelope) CheckTimeout() bool { ... }
```

#### Envelope Registry

```go
// Registry maps role names to their EnvelopeDef.
type Registry struct {
    defs map[string]*EnvelopeDef
}

// Lookup returns the EnvelopeDef for a role, or error if unregistered.
func (r *Registry) Lookup(role string) (*EnvelopeDef, error) { ... }

// Register adds or updates an EnvelopeDef for a role.
func (r *Registry) Register(def *EnvelopeDef) { ... }

// NewDefaultRegistry returns a registry with all built-in role definitions.
func NewDefaultRegistry() *Registry { ... }
```

Default budget configuration (from Requirement 2.7):

| Role | Max Tokens | Max Wall Time | Max Retries |
|------|-----------|---------------|-------------|
| Polecat | 200,000 | 30 min | 1 |
| Security_Reviewer | 50,000 | 10 min | 1 |
| Quality_Reviewer | 50,000 | 10 min | 1 |
| Mayor_Tick | 20,000 | 5 min | 0 |
| Witness health check | 10,000 | 2 min | 0 |
| Deacon patrol | 10,000 | 2 min | 0 |

#### Input/Output Contracts

Contracts are Go structs with `validate` struct tags. Validation uses a lightweight tag-based validator (similar to `go-playground/validator` but simpler — we only need `required`, `oneof`, and `min`/`max`).

```go
// PolecatInput is the Input_Contract for the Polecat role.
type PolecatInput struct {
    BeadID      string `json:"bead_id"      validate:"required"`
    FormulaName string `json:"formula_name"  validate:"required"`
    RigName     string `json:"rig_name"      validate:"required"`
}

// PolecatOutput is the Output_Contract for the Polecat role.
type PolecatOutput struct {
    Branch       string   `json:"branch"        validate:"required"`
    FilesChanged []string `json:"files_changed"`
    TestResults  TestResults `json:"test_results"`
    Status       string   `json:"status"        validate:"required,oneof=COMPLETED ESCALATED DEFERRED"`
}

type TestResults struct {
    PassCount int `json:"pass_count" validate:"min=0"`
    FailCount int `json:"fail_count" validate:"min=0"`
    SkipCount int `json:"skip_count" validate:"min=0"`
}

// ValidateInput validates a struct against its tags.
// Returns nil if valid, or a list of validation errors.
func ValidateInput(v interface{}) []ValidationError { ... }

// ValidateOutput validates a struct against its tags.
func ValidateOutput(v interface{}) []ValidationError { ... }
```

#### Integration with Existing Code

The envelope wraps existing dispatch and completion paths without replacing them:

**`gt sling` (dispatch path):**
```
gt sling <bead> <rig>
  → envelope.New(role="polecat", input=PolecatInput{...})
  → envelope.Transition(INITIALIZING → VALIDATING_INPUT)
  → envelope.ValidateInput(input)
  → envelope.Transition(VALIDATING_INPUT → DISPATCHED)
  → [existing sling logic: spawn polecat, hook bead, start session]
  → envelope.Transition(DISPATCHED → RUNNING)
```

**`gt done` (completion path):**
```
gt done
  → [existing done logic: push branch, submit MR]
  → envelope.Transition(RUNNING → VALIDATING_OUTPUT)
  → envelope.ValidateOutput(PolecatOutput{...})
  → envelope.Transition(VALIDATING_OUTPUT → COMPLETED)
  → [existing: send POLECAT_DONE mail]
```

If validation fails at either end, the envelope transitions to FAILED and logs the errors. The existing flow is aborted with a clear error message. This is backward-compatible because rigs without envelope config skip validation entirely.


### 2. Review Pipeline (`internal/review/`)

The review pipeline inserts between polecat completion and merge queue submission. It intercepts the existing flow at `handlePolecatDonePendingMR` in `internal/witness/handlers.go`.

#### Pipeline Flow

```mermaid
sequenceDiagram
    participant P as Polecat
    participant W as Witness
    participant RP as Review Pipeline
    participant SA as Static Analysis
    participant SR as Security Reviewer
    participant QR as Quality Reviewer
    participant R as Refinery

    P->>W: POLECAT_DONE (with MR)
    W->>RP: StartReview(branch, issue, diff)
    RP->>SA: Stage 1: lint, test, typecheck
    SA-->>RP: APPROVE
    RP->>SR: Stage 2: security review
    SR-->>RP: APPROVE
    RP->>QR: Stage 3: quality review
    QR-->>RP: APPROVE
    RP-->>W: Pipeline APPROVED
    W->>R: MERGE_READY (existing flow)

    Note over RP,P: On REQUEST_CHANGES:
    RP-->>P: Typed feedback (findings)
    P->>W: POLECAT_DONE (resubmit)
    Note over RP: Cycle counter incremented
    Note over RP: If cycles >= max_cycles → escalate to human
```

#### Core Types

```go
package review

import "time"

// Verdict is the outcome of a review stage.
type Verdict string

const (
    VerdictApprove        Verdict = "APPROVE"
    VerdictRequestChanges Verdict = "REQUEST_CHANGES"
)

// Finding represents a single issue found during review.
type Finding struct {
    Severity    string `json:"severity"` // "error", "warning", "info"
    Category    string `json:"category,omitempty"`
    FilePath    string `json:"file_path"`
    LineStart   int    `json:"line_start,omitempty"`
    LineEnd     int    `json:"line_end,omitempty"`
    Description string `json:"description"`
}

// ReviewResult is the typed output of every review stage.
type ReviewResult struct {
    StageID   string    `json:"stage_id"`
    StageName string    `json:"stage_name"`
    Verdict   Verdict   `json:"verdict"`
    Findings  []Finding `json:"findings"`
    Feedback  string    `json:"feedback,omitempty"`
    Duration  time.Duration `json:"duration"`
    Timestamp time.Time `json:"timestamp"`
}

// PipelineResult is the aggregate result of all stages.
type PipelineResult struct {
    Branch       string         `json:"branch"`
    IssueID      string         `json:"issue_id"`
    StageResults []ReviewResult `json:"stage_results"`
    FinalVerdict Verdict        `json:"final_verdict"`
    CycleCount   int            `json:"cycle_count"`
    TotalDuration time.Duration `json:"total_duration"`
}
```

#### Stage Interface

```go
// Stage is the interface every review stage implements.
type Stage interface {
    Name() string
    Run(ctx context.Context, input StageInput) (*ReviewResult, error)
}

// StageInput contains the data each stage needs.
type StageInput struct {
    Diff       string // unified diff
    Branch     string
    IssueID    string
    RigName    string
    Context    string // relevant code/docs for quality reviewer
    WorkDir    string // rig working directory
}
```

#### Static Analysis Stage

The static analysis stage runs deterministic checks — no LLM, no envelope needed.

```go
// StaticAnalysisStage runs lint, test, and typecheck commands.
type StaticAnalysisStage struct {
    LintCmd      string        // e.g., "golangci-lint run"
    TestCmd      string        // e.g., "go test ./..."
    TypeCheckCmd string        // e.g., "go vet ./..."
    Timeout      time.Duration // default 5 min
}

func (s *StaticAnalysisStage) Name() string { return "static_analysis" }

func (s *StaticAnalysisStage) Run(ctx context.Context, input StageInput) (*ReviewResult, error) {
    // Execute each command in the polecat's worktree (read-only).
    // Parse output into Findings.
    // Return APPROVE if all pass, REQUEST_CHANGES if any fail.
}
```

#### LLM Reviewer Stages

Security and Quality reviewers are short-lived, read-only LLM sessions. They do NOT need tmux, worktrees, or persistent identity. They run as Go subprocess invocations of the LLM API with their own envelopes for budget/timeout enforcement.

```go
// LLMReviewerStage wraps an LLM call inside an envelope.
type LLMReviewerStage struct {
    RoleName string          // "security_reviewer" or "quality_reviewer"
    Envelope *envelope.Envelope
    Prompt   func(StageInput) string // builds the review prompt
}

func (s *LLMReviewerStage) Name() string { return s.RoleName }

func (s *LLMReviewerStage) Run(ctx context.Context, input StageInput) (*ReviewResult, error) {
    // 1. Envelope transitions: INITIALIZING → VALIDATING_INPUT → DISPATCHED → RUNNING
    // 2. Call LLM API with diff + prompt
    // 3. Parse structured JSON response into ReviewResult
    // 4. Envelope transitions: RUNNING → VALIDATING_OUTPUT → COMPLETED
    // 5. Return ReviewResult
}
```

#### Pipeline Orchestrator

```go
// Pipeline orchestrates the sequential execution of review stages.
type Pipeline struct {
    Stages    []Stage
    MaxCycles int // default 2
    Config    *PipelineConfig
}

// Run executes all stages in order. Returns on first REQUEST_CHANGES
// or after all stages APPROVE.
func (p *Pipeline) Run(ctx context.Context, input StageInput) (*PipelineResult, error) { ... }
```

#### Per-Rig Configuration

```go
// PipelineConfig controls which stages are enabled per rig.
type PipelineConfig struct {
    Enabled       bool     `json:"enabled"`        // false = skip pipeline entirely
    Stages        []string `json:"stages"`          // ["static_analysis", "security_reviewer", "quality_reviewer"]
    MaxCycles     int      `json:"max_cycles"`      // default 2
    LintCmd       string   `json:"lint_cmd"`
    TestCmd       string   `json:"test_cmd"`
    TypeCheckCmd  string   `json:"typecheck_cmd"`
    StaticTimeout string   `json:"static_timeout"`  // default "5m"
}
```

Stored in the rig's `config.json` under a `review_pipeline` key. Rigs without this key skip the pipeline entirely (backward-compatible, Requirement 10.7).

#### Integration Point: `internal/witness/handlers.go`

The review pipeline intercepts `handlePolecatDonePendingMR`. The modification is minimal:

```go
// In handlePolecatDonePendingMR, after creating cleanup wisp:
func handlePolecatDonePendingMR(...) *HandlerResult {
    // ... existing: create cleanup wisp ...

    // NEW: Check if review pipeline is enabled for this rig
    pipelineCfg := review.LoadConfig(workDir, rigName)
    if pipelineCfg != nil && pipelineCfg.Enabled {
        diff := getDiffForBranch(bd, workDir, payload.Branch)
        input := review.StageInput{
            Diff: diff, Branch: payload.Branch,
            IssueID: payload.IssueID, RigName: rigName,
            WorkDir: workDir,
        }
        result, err := review.NewPipeline(pipelineCfg).Run(ctx, input)
        if err != nil {
            // Pipeline error → fall through to existing flow (fail-open)
            log.Printf("review pipeline error: %v, proceeding to merge", err)
        } else if result.FinalVerdict == review.VerdictRequestChanges {
            // Send feedback to polecat, don't proceed to refinery
            sendReviewFeedback(workDir, rigName, payload, result)
            return handleReviewFeedbackResult(result, payload, handlerResult)
        }
        // APPROVE → record results on bead, continue to refinery
        recordReviewResults(bd, workDir, payload.IssueID, result)
    }

    // Existing flow: notify refinery MERGE_READY
    notifyRefineryMergeReady(workDir, rigName, result)
    // ...
}
```


### 3. Refinery Envelope

The Refinery is already mostly deterministic. The envelope formalizes its I/O contracts.

```go
// RefineryInput is the Input_Contract for the Refinery role.
type RefineryInput struct {
    Branch    string `json:"branch"     validate:"required"`
    IssueID   string `json:"issue_id"   validate:"required"`
    Polecat   string `json:"polecat"    validate:"required"`
    RigName   string `json:"rig_name"   validate:"required"`
}

// RefineryOutput is the Output_Contract for the Refinery role.
type RefineryOutput struct {
    MergeStatus string `json:"merge_status" validate:"required,oneof=MERGED FAILED CONFLICT"`
    MergeCommit string `json:"merge_commit,omitempty"` // required when MERGED
    Error       string `json:"error,omitempty"`         // required when FAILED/CONFLICT
}
```

Integration: The envelope wraps `HandleMergeReady` in `internal/protocol/refinery_handlers.go`. Input validation happens before the merge attempt; output validation happens before sending MERGED/MERGE_FAILED/REWORK_REQUEST mail.

### 4. Witness Envelope

```go
// WitnessHealthReport is the typed output of a Witness health check.
type WitnessHealthReport struct {
    PolecatCount  int `json:"polecat_count"`
    WorkingCount  int `json:"working_count"`
    IdleCount     int `json:"idle_count"`
    StalledCount  int `json:"stalled_count"`
    ZombieCount   int `json:"zombie_count"`
    ActionsTaken  []string `json:"actions_taken"`
}
```

The Witness envelope wraps the patrol cycle. Deterministic health checks (session liveness, heartbeat staleness) run without LLM. The LLM is invoked only for triage decisions (nudge vs. recycle vs. escalate) when a stalled polecat is detected.

### 5. Deacon Envelope

```go
// DeaconPatrolReport is the typed output of a Deacon patrol cycle.
type DeaconPatrolReport struct {
    ChecksPerformed []string `json:"checks_performed"`
    IssuesDetected  []string `json:"issues_detected"`
    ActionsTaken    []string `json:"actions_taken"`
    Escalations     []string `json:"escalations_created"`
}
```

The Deacon envelope wraps the daemon heartbeat patrol. Deterministic checks (Dolt health, session liveness, convoy status, Dog completion) execute without LLM. The LLM is invoked only for escalation triage (severity classification and routing).

### 6. Mayor Deterministic Tick

The Mayor tick runs as a goroutine in the daemon, separate from the existing Mayor agent session. It executes deterministic orchestration on a 5-minute cadence.

```go
// TickReport is the typed output of each Mayor tick.
type TickReport struct {
    Timestamp       time.Time          `json:"timestamp"`
    Metrics         MetricsSummary     `json:"metrics"`
    ConvoyStatuses  []ConvoyStatus     `json:"convoy_statuses"`
    EscalationCount int                `json:"escalation_count"`
    AgentHealth     AgentHealthSummary `json:"agent_health"`
    LLMDecisions    []string           `json:"llm_decisions,omitempty"`
    Duration        time.Duration      `json:"duration"`
}

// MayorTick runs one tick of the deterministic scheduler.
type MayorTick struct {
    Cadence    time.Duration // default 5 min
    Aggregator *metrics.Aggregator
    Registry   *envelope.Registry
}

func (t *MayorTick) Run(ctx context.Context) (*TickReport, error) {
    report := &TickReport{Timestamp: time.Now()}
    // 1. Compute metrics (deterministic)
    // 2. Check convoy completion/stranded (deterministic)
    // 3. Check pending escalations (deterministic)
    // 4. Check agent health (deterministic)
    // 5. If judgment needed → invoke LLM within Mayor envelope budget
    // 6. Produce TickReport
    return report, nil
}
```

Integration: The daemon starts the Mayor tick goroutine alongside the existing ConvoyManager. It's context-cancellable and stops on daemon shutdown.

```go
// In daemon.go Run():
mayorTick := NewMayorTick(d.config, d.metricsAggregator, d.envelopeRegistry)
go mayorTick.Start(d.ctx) // context-cancellable
```


### 7. Metrics Aggregator (`internal/metrics/`)

The metrics aggregator computes four categories of metrics on each daemon heartbeat tick and writes them to a local SQLite database.

#### Metric Categories

| Category | Metrics | Source |
|----------|---------|--------|
| Throughput | Beads closed/hour, convoys landed/day, mean time to close | Dolt `issues` + `events` tables |
| Quality | Review pass rate, cycle count distribution, merge conflict rate | Review pipeline results on beads |
| Cost | Tokens/bead, $/convoy, cost/role/day | OTel `agent.usage` records + envelope token tracking |
| Health | Polecat completion rate, agent uptime %, Dolt query latency (p50/p95), escalation rate, stranded convoy count | Dolt + tmux session status |

#### SQLite Schema

```sql
CREATE TABLE IF NOT EXISTS metrics (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp TEXT NOT NULL,          -- RFC3339
    category TEXT NOT NULL,           -- throughput, quality, cost, health
    metric_name TEXT NOT NULL,        -- e.g., "beads_closed_per_hour"
    value REAL NOT NULL,
    labels TEXT DEFAULT '{}',         -- JSON: {"rig":"gastown","role":"polecat"}
    UNIQUE(timestamp, category, metric_name, labels)
);

CREATE INDEX idx_metrics_time ON metrics(timestamp);
CREATE INDEX idx_metrics_category ON metrics(category, metric_name);
```

Location: `~/gt/.runtime/metrics.db`

Retention: 30 days. The aggregator prunes rows older than 30 days on each tick.

#### Aggregator Interface

```go
package metrics

// Aggregator computes metrics on each daemon heartbeat.
type Aggregator struct {
    store    *Store          // SQLite store
    townRoot string
    stores   map[string]beadsdk.Storage // Dolt stores per rig
}

// Tick computes all metrics and writes them to the store.
// Must complete within 10 seconds.
func (a *Aggregator) Tick(ctx context.Context) error { ... }

// Query returns metric values for a given name and time range.
func (a *Aggregator) Query(name string, from, to time.Time) ([]MetricPoint, error) { ... }

// Latest returns the most recent value for each metric.
func (a *Aggregator) Latest() (map[string]MetricPoint, error) { ... }
```

#### Daemon Integration

The aggregator runs as heartbeat step 16 (after log rotation at step 15):

```go
// In daemon.go heartbeat():
// 16. Compute and store metrics
if d.metricsAggregator != nil {
    ctx, cancel := context.WithTimeout(d.ctx, 10*time.Second)
    defer cancel()
    if err := d.metricsAggregator.Tick(ctx); err != nil {
        d.logger.Printf("Metrics aggregation error: %v", err)
    }
}
```

#### Dashboard Integration

The existing `gt dashboard` web server (`internal/web/`) gains a `/metrics` endpoint:

```go
// In web/metrics.go
type MetricsHandler struct {
    aggregator *metrics.Aggregator
}

func (h *MetricsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    // GET /metrics/latest → JSON of current metric values
    // GET /metrics/history?name=...&from=...&to=... → time-series data
    // GET /metrics → HTML dashboard page with charts
}
```

The HTML dashboard uses embedded JavaScript (no build step) with a lightweight charting library for trend visualization. It auto-refreshes every 10 seconds via polling.


## Data Models

### Envelope State (persisted as JSON on agent bead metadata)

```json
{
  "envelope": {
    "id": "env-abc123",
    "role": "polecat",
    "state": "RUNNING",
    "budget": {"max_tokens": 200000, "max_wall_time": "30m"},
    "retry_policy": {"max_retries": 1, "backoff": "30s"},
    "tokens_used": 45000,
    "retry_count": 0,
    "dispatched_at": "2026-04-01T10:00:00Z",
    "transitions": [
      {"from": "INITIALIZING", "to": "VALIDATING_INPUT", "timestamp": "..."},
      {"from": "VALIDATING_INPUT", "to": "DISPATCHED", "timestamp": "..."},
      {"from": "DISPATCHED", "to": "RUNNING", "timestamp": "..."}
    ]
  }
}
```

Storage: The envelope state is stored in the agent bead's `metadata` JSON field (existing column in the `issues` table). This avoids schema changes. The envelope state is written on each transition.

### ReviewResult (persisted as JSON on issue bead metadata)

```json
{
  "review_pipeline": {
    "branch": "polecat/Toast/gt-abc@1234",
    "issue_id": "gt-abc",
    "final_verdict": "APPROVE",
    "cycle_count": 1,
    "total_duration": "2m30s",
    "stage_results": [
      {
        "stage_name": "static_analysis",
        "verdict": "APPROVE",
        "findings": [],
        "duration": "45s"
      },
      {
        "stage_name": "security_reviewer",
        "verdict": "APPROVE",
        "findings": [],
        "duration": "1m"
      },
      {
        "stage_name": "quality_reviewer",
        "verdict": "APPROVE",
        "findings": [
          {
            "severity": "info",
            "category": "naming",
            "file_path": "internal/foo/bar.go",
            "line_start": 42,
            "description": "Consider a more descriptive name"
          }
        ],
        "duration": "45s"
      }
    ]
  }
}
```

Storage: Stored in the work bead's `metadata` JSON field. This provides a permanent record of review results alongside the work item.

### TickReport (persisted as JSON in SQLite metrics store)

```json
{
  "timestamp": "2026-04-01T10:05:00Z",
  "metrics": {
    "beads_closed_per_hour": 3.5,
    "convoys_landed_today": 2,
    "mean_time_to_close_hours": 1.2
  },
  "convoy_statuses": [
    {"id": "hq-cv-abc", "status": "open", "progress": "3/5"}
  ],
  "escalation_count": 0,
  "agent_health": {
    "total_agents": 8,
    "healthy": 7,
    "stalled": 1,
    "zombie": 0
  },
  "llm_decisions": [],
  "duration": "1.2s"
}
```

### Per-Rig Envelope Configuration

Stored in `<rig>/config.json` under an `envelopes` key:

```json
{
  "envelopes": {
    "enabled": true,
    "review_pipeline": {
      "enabled": true,
      "stages": ["static_analysis", "security_reviewer", "quality_reviewer"],
      "max_cycles": 2,
      "lint_cmd": "golangci-lint run ./...",
      "test_cmd": "go test ./...",
      "typecheck_cmd": "go vet ./...",
      "static_timeout": "5m"
    },
    "budget_overrides": {
      "polecat": {"max_tokens": 300000, "max_wall_time": "45m"}
    }
  }
}
```

Rigs without this key operate in legacy mode (Requirement 15.4).

### Backward Compatibility Strategy

| Existing Interface | Change | Backward Compatible? |
|---|---|---|
| `gt sling <bead> <rig>` | Wraps input validation if envelopes enabled | Yes — no-op when disabled |
| `gt done` | Wraps output validation if envelopes enabled | Yes — no-op when disabled |
| `gt convoy` | Unchanged | Yes |
| tmux session management | Unchanged | Yes |
| Beads/Dolt storage | Uses existing `metadata` JSON field | Yes — no schema changes |
| POLECAT_DONE mail | Review pipeline intercepts before MERGE_READY | Yes — skipped when pipeline disabled |
| `gt dashboard` | Adds `/metrics` routes | Yes — existing routes unchanged |


## Correctness Properties

*A property is a characteristic or behavior that should hold true across all valid executions of a system — essentially, a formal statement about what the system should do. Properties serve as the bridge between human-readable specifications and machine-verifiable correctness guarantees.*

### Property 1: Envelope state machine validity

*For any* sequence of transitions applied to an Envelope, the Envelope's state SHALL always be one of the defined states (INITIALIZING, VALIDATING_INPUT, DISPATCHED, RUNNING, VALIDATING_OUTPUT, COMPLETED, FAILED, TIMED_OUT, RETRYING, ESCALATED), and only valid transitions between states shall succeed.

**Validates: Requirements 1.1**

### Property 2: Transition event completeness

*For any* valid state transition on an Envelope, the emitted Transition event SHALL contain a non-empty envelope ID, a non-empty role name, the correct previous state, the correct new state, and a timestamp that is not before the previous transition's timestamp.

**Validates: Requirements 1.2**

### Property 3: Input contract validation correctness

*For any* Input_Contract struct (PolecatInput, RefineryInput, SecurityReviewerInput, QualityReviewerInput) and any Envelope, if all required fields are present and well-formed then ValidateInput SHALL return no errors and the Envelope SHALL transition from VALIDATING_INPUT to DISPATCHED; if any required field is missing or malformed then ValidateInput SHALL return at least one error and the Envelope SHALL transition to FAILED.

**Validates: Requirements 1.3, 1.4, 3.1, 6.1, 8.2, 9.2**

### Property 4: Output contract validation correctness

*For any* Output_Contract struct (PolecatOutput, RefineryOutput, ReviewResult) and any Envelope in VALIDATING_OUTPUT state, if all required fields are present and well-formed then ValidateOutput SHALL return no errors and the Envelope SHALL transition to COMPLETED; if any required field is missing or malformed then ValidateOutput SHALL return at least one error and the Envelope SHALL transition to FAILED.

**Validates: Requirements 1.5, 1.6, 3.2, 3.4, 6.2**

### Property 5: Registry lookup correctness

*For any* role name, if the role is registered in the Envelope_Registry then Lookup SHALL return the corresponding EnvelopeDef with no error; if the role is not registered then Lookup SHALL return an error.

**Validates: Requirements 1.7**

### Property 6: Wall-time timeout enforcement

*For any* Envelope in RUNNING state with a configured max_wall_time, if the elapsed time since DISPATCHED exceeds max_wall_time then CheckTimeout SHALL return true and the Envelope SHALL transition to TIMED_OUT.

**Validates: Requirements 2.1, 2.2**

### Property 7: Token budget enforcement

*For any* Envelope with a configured max_tokens budget and any sequence of RecordTokens calls, the cumulative tokens_used SHALL equal the sum of all recorded counts, and if tokens_used exceeds max_tokens then CheckBudget SHALL return true and the Envelope SHALL transition to TIMED_OUT.

**Validates: Requirements 2.3, 2.4**

### Property 8: Retry policy execution

*For any* Envelope in TIMED_OUT state with a RetryPolicy, if retry_count < max_retries then the Envelope SHALL transition through RETRYING to DISPATCHED and increment retry_count; if retry_count >= max_retries then the Envelope SHALL transition to ESCALATED.

**Validates: Requirements 2.5, 2.6**

### Property 9: Tick report completeness

*For any* Mayor_Tick execution given a set of open convoys, pending escalations, and agent states, the resulting TickReport SHALL contain: a non-nil metrics summary, convoy statuses covering all open convoys, an escalation count matching the number of pending escalations, and an agent health summary covering all agents.

**Validates: Requirements 4.2, 4.3, 4.4, 4.5, 4.7**

### Property 10: Polecat health classification

*For any* polecat state, if the polecat has no tmux session and has an active hook then it SHALL be classified as zombie; if the polecat has a session but no activity for longer than the configured threshold then it SHALL be classified as stalled; these classifications SHALL be mutually exclusive with working and idle.

**Validates: Requirements 5.2, 5.3**

### Property 11: Witness health report count invariant

*For any* Witness health report, the polecat_count SHALL equal the sum of working_count + idle_count + stalled_count + zombie_count.

**Validates: Requirements 5.5**

### Property 12: REQUEST_CHANGES requires findings

*For any* ReviewResult with verdict REQUEST_CHANGES, the findings list SHALL be non-empty and every finding SHALL have a non-empty file_path and a non-empty description.

**Validates: Requirements 8.4, 9.4**

### Property 13: Pipeline stage ordering

*For any* Review_Pipeline execution where all stages produce APPROVE, the stage_results in the PipelineResult SHALL appear in the same order as the configured stages, and the final_verdict SHALL be APPROVE.

**Validates: Requirements 10.1, 10.2, 10.5**

### Property 14: Review cycle enforcement

*For any* Review_Pipeline execution, each REQUEST_CHANGES verdict SHALL increment the cycle_count by one, and if cycle_count reaches max_cycles then the pipeline SHALL escalate to human review rather than sending feedback to the polecat.

**Validates: Requirements 10.3, 10.4**

### Property 15: Pipeline results recorded on bead

*For any* completed Review_Pipeline execution, the recorded cycle_count and per-stage verdicts on the bead SHALL match the actual PipelineResult values.

**Validates: Requirements 10.8**

### Property 16: Static analysis verdict correctness

*For any* set of static analysis check results, if all checks pass then the ReviewResult verdict SHALL be APPROVE with no findings; if any check fails then the verdict SHALL be REQUEST_CHANGES with at least one finding containing the failing check output.

**Validates: Requirements 11.2, 11.3**

### Property 17: Metrics computation correctness

*For any* set of bead close events, review results, token usage records, and agent health data, the Metrics_Aggregator SHALL compute mathematically correct values: throughput (beads_closed_per_hour = count of closes in window / hours), quality (pass_rate = first-pass approvals / total reviews), cost (tokens_per_bead = total tokens / beads completed), and health metrics (completion_rate = completed / total assigned).

**Validates: Requirements 12.1, 12.2, 12.3, 12.4**

### Property 18: Metrics store round-trip and retention

*For any* metric value written to the SQLite store, querying for that metric by name and time range SHALL return the written value. *For any* metric older than 30 days, it SHALL be pruned and not returned by queries.

**Validates: Requirements 12.5**

### Property 19: Serialization round-trip

*For any* valid instance of ReviewResult, Envelope state, TickReport, PolecatInput, PolecatOutput, RefineryInput, RefineryOutput, DeaconPatrolReport, or WitnessHealthReport, serializing to JSON and deserializing back SHALL produce a value equal to the original.

**Validates: Requirements 1.8, 14.1, 14.2, 14.3, 14.4**


## Error Handling

### Envelope Errors

| Error Condition | Handling | Recovery |
|---|---|---|
| Input validation failure | Envelope → FAILED, log validation errors, abort dispatch | Operator fixes input and retries `gt sling` |
| Output validation failure | Envelope → FAILED, log missing fields, POLECAT_DONE mail blocked | Polecat resubmits with complete output via `gt done` |
| Wall-time timeout | Envelope → TIMED_OUT, execute retry policy | Retry with fresh session; escalate after max retries |
| Token budget exceeded | Envelope → TIMED_OUT, execute retry policy | Retry with fresh session; escalate after max retries |
| Retries exhausted | Envelope → ESCALATED, create escalation bead (severity HIGH) | Human reviews and resolves |
| Unregistered role lookup | Registry returns error, dispatch aborted | Operator registers the role or fixes config |

### Review Pipeline Errors

| Error Condition | Handling | Recovery |
|---|---|---|
| Static analysis timeout | Stage produces REQUEST_CHANGES with timeout finding | Polecat receives feedback, can resubmit |
| LLM reviewer timeout | Reviewer envelope → TIMED_OUT, stage fails | Pipeline falls through to merge (fail-open) |
| LLM reviewer returns invalid JSON | Parse error, stage fails | Pipeline falls through to merge (fail-open) |
| Pipeline error (any stage) | Log error, proceed to merge queue | Fail-open: don't block merges on pipeline bugs |
| Max review cycles reached | Escalate to human review | Human reviews and approves/rejects |

**Fail-open design decision**: The review pipeline fails open — if the pipeline itself errors (not a REQUEST_CHANGES verdict, but an infrastructure failure), work proceeds to the merge queue. This prevents pipeline bugs from blocking all merges. The error is logged and surfaced in the metrics dashboard.

### Metrics Aggregator Errors

| Error Condition | Handling | Recovery |
|---|---|---|
| SQLite write failure | Log error, skip this tick | Next tick retries; SQLite is local, failures are rare |
| Dolt query timeout | Log error, use stale data for that metric | Next tick retries with fresh query |
| Computation exceeds 10s | Context cancelled, partial results discarded | Next tick runs fresh |
| SQLite database corruption | Log error, recreate database | Metrics history lost but system continues |

### Backward Compatibility Errors

| Error Condition | Handling | Recovery |
|---|---|---|
| Rig has no envelope config | Skip all envelope logic, operate in legacy mode | No action needed — this is the default |
| Envelope config is malformed | Log warning, operate in legacy mode for that rig | Operator fixes config |
| Review pipeline config missing | Skip pipeline, submit directly to merge queue | No action needed — backward-compatible default |


## Testing Strategy

### Dual Testing Approach

This feature uses both unit tests and property-based tests. Unit tests verify specific examples, edge cases, and integration points. Property-based tests verify universal properties across randomly generated inputs.

### Property-Based Testing Configuration

- **Library**: [rapid](https://github.com/flyingmutant/rapid) — Go property-based testing library (mature, well-maintained, good shrinking)
- **Minimum iterations**: 100 per property test
- **Tag format**: Each property test includes a comment referencing the design property:
  ```go
  // Feature: agent-envelopes, Property 1: Envelope state machine validity
  ```
- **Each correctness property is implemented by a single property-based test**

### Property Test Plan

| Property | Test Description | Generator Strategy |
|---|---|---|
| P1: State machine validity | Generate random transition sequences, verify state is always valid | Random `State` values + random transition attempts |
| P2: Transition event completeness | Generate random valid transitions, verify event fields | Random `(from, to)` pairs from valid transition table |
| P3: Input contract validation | Generate random contract structs with valid/invalid fields | Random strings (including empty, whitespace, special chars) for each field |
| P4: Output contract validation | Generate random output structs with valid/invalid fields | Random strings + random `oneof` values + invalid status strings |
| P5: Registry lookup | Generate random role names, register subset, verify lookup | Random strings as role names, random subset registered |
| P6: Wall-time timeout | Generate random budgets and elapsed times, verify timeout detection | Random `Duration` values for budget and elapsed |
| P7: Token budget | Generate random token sequences and budgets, verify cumulative tracking | Random `[]int` token counts, random `int` budget |
| P8: Retry policy | Generate random retry policies and failure counts, verify transitions | Random `int` max_retries, random failure sequences |
| P9: Tick report completeness | Generate random convoy/escalation/agent states, verify report | Random slices of convoy/agent structs |
| P10: Polecat health classification | Generate random polecat states (session alive/dead, hook active/inactive, activity time) | Random `bool` + random `time.Time` combinations |
| P11: Health report count invariant | Generate random count distributions, verify sum | Random `int` values for each category |
| P12: REQUEST_CHANGES findings | Generate random ReviewResults with REQUEST_CHANGES verdict | Random `Finding` slices, verify non-empty + fields present |
| P13: Pipeline stage ordering | Generate random stage configs and all-APPROVE results | Random stage name slices, verify order preserved |
| P14: Review cycle enforcement | Generate random cycle counts and max_cycles, verify escalation | Random `int` pairs |
| P15: Pipeline results on bead | Generate random PipelineResults, verify recorded data matches | Random `PipelineResult` structs |
| P16: Static analysis verdict | Generate random check results (pass/fail), verify verdict | Random `[]bool` check results |
| P17: Metrics computation | Generate random event sets, verify arithmetic | Random `[]time.Time` close events, random token counts |
| P18: Metrics store round-trip | Generate random metric values, write and read back | Random `float64` values, random timestamps, random names |
| P19: Serialization round-trip | Generate random instances of all types, marshal/unmarshal | Random struct generation for each type |

### Unit Test Plan

| Area | Tests | Purpose |
|---|---|---|
| Envelope state machine | Test each valid transition, test each invalid transition | Verify transition table correctness |
| Default budget values | Verify Polecat=200k/30m, SecurityReviewer=50k/10m, etc. | Requirement 2.7 |
| Polecat backward compat | `gt sling` without envelope config works unchanged | Requirement 3.5, 15.1 |
| Review pipeline integration | Mock stages, verify APPROVE→next stage, REQUEST_CHANGES→feedback | Integration flow |
| Pipeline fail-open | Simulate stage error, verify work proceeds to merge | Error handling |
| Max cycles escalation | Pipeline with cycle_count=max_cycles, verify escalation | Requirement 10.4 |
| No pipeline config | Rig without config, verify direct merge queue submission | Requirement 10.7 |
| Static analysis timeout | Simulate timeout, verify REQUEST_CHANGES with timeout finding | Requirement 11.5 |
| Metrics retention | Write metric, advance clock 31 days, verify pruned | Requirement 12.5 |
| Dashboard API | GET /metrics/latest returns all categories | Requirement 13.2 |
| Legacy mode | Rig without envelope config, verify no validation | Requirement 15.4 |

### Integration Test Plan

| Test | What It Verifies |
|---|---|
| Sling → Envelope → Polecat spawn | Input validation wraps existing sling flow |
| Done → Envelope → POLECAT_DONE | Output validation wraps existing done flow |
| POLECAT_DONE → Review Pipeline → MERGE_READY | Pipeline intercepts witness handler correctly |
| Daemon heartbeat → Metrics tick | Aggregator runs as step 16 |
| Mayor tick goroutine lifecycle | Starts with daemon, stops on shutdown |

