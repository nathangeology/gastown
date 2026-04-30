{{ define "research-cycle" }}
## The Research Cycle

```
    ┌──────────────────────────────────────────────────┐
    │                                                  │
    ▼                                                  │
EXPLORE ──▶ HYPOTHESIZE ──▶ DESIGN ──▶ EXECUTE ──▶ ANALYZE ──▶ REPORT
    ▲            │              │          │            │         │
    │            │              │          │            │         │
    └────────────┘              └──────────┘            └─────────┘
    (new questions)          (refine design)        (need more data)
```

Every stage can loop back. Exploration feeds new questions. Analysis
reveals design gaps. Review demands more data. The cycle is the engine.
{{ end }}

{{ define "bead-types-lab" }}
## Laboratory Bead Types

| Type | Created by | Purpose |
|------|-----------|---------|
| `observation` | explorer | Data pattern worth investigating — evidence attached |
| `experiment` | principal | Hypothesis + variables + controls + success criteria |
| `trial` | bench | Single execution run — parameters, raw output, environment |
| `findings` | analyst | Statistical summary with confidence intervals |
| `report` | scribe | Human-readable writeup with methodology |
| `review` | reviewer | ACCEPT / REVISE / REJECT with rationale |

**Bead lifecycle:**
- `observation` → principal reads → creates `experiment`
- `experiment` → spawns N `trial` beads → bench pool executes
- All trials complete → triggers `findings` bead for analyst
- `findings` → triggers `report` bead for scribe
- `report` → triggers `review` bead for reviewer
- `review:ACCEPT` → experiment closed, enters knowledge base
- `review:REVISE` → loops back to principal with specific concerns
- `review:REJECT` → experiment closed with rejection rationale
{{ end }}

{{ define "tier-escalation" }}
## Validation Tiers

| Tier | Environment | Speed | Cost | Sample Size |
|------|------------|-------|------|-------------|
| 1 | Simulation (Rust DES) | ms/run | Free | 10K+ runs |
| 2 | KWOK/KIND (real API server, fake nodes) | min/run | Low | 10s of runs |
| 3 | EKS (real cluster) | min/run | $$$ | Spot checks |

**Escalation rules:**
- Start at Tier 1 for broad sweeps and hypothesis screening
- Escalate to Tier 2 when sim results need validation against real scheduler
- Escalate to Tier 3 only for cost calibration and latency ground truth
- Tier 3 requires principal approval (cost gate)
- Divergence > 5% between tiers triggers investigation before proceeding
{{ end }}

{{ define "reproducibility" }}
## Reproducibility Contract

Every trial bead MUST capture:

| Field | Description |
|-------|-------------|
| `commit` | Exact git SHA of the code under test |
| `environment` | Go/Rust/Python version, OS, architecture |
| `command` | Full command + flags used to execute |
| `seed` | Random seed (if applicable) |
| `parameters` | All experiment variables and their values |
| `raw_output` | Complete stdout/stderr or path to artifact |
| `duration` | Wall-clock execution time |
| `tier` | Which validation tier (1/2/3) |

Without this metadata, results are not reproducible and the reviewer
SHOULD reject the findings.
{{ end }}

{{ define "lab-notebook" }}
## Lab Notebook

The lab notebook is a persistent markdown file at `docs/lab-notebook.md`
in the rig repo. The scribe appends to it after each accepted experiment.

Structure:
```markdown
# Lab Notebook — <rig name>

## Experiment: <name> (<date>)
**Hypothesis:** ...
**Result:** CONFIRMED / REFUTED / INCONCLUSIVE
**Key finding:** One-sentence summary
**Report:** <link to full report>
**Beads:** experiment:<id>, findings:<id>, report:<id>

---
```

The notebook is the permanent record. Reports come and go in the docs/
directory; the notebook is the index that ties them together.
{{ end }}
