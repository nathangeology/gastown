{{ define "forge-cycle" }}
## The Forge Cycle

```
DESIGN (RFC) ←→ FEEDBACK ←→ REFINE ←→ IMPLEMENT ←→ REVIEW ←→ UPSTREAM
     ↑                                                          │
     └──────────── gap analysis, new questions ─────────────────┘
```

Every stage feeds back. Reviewer feedback refines the RFC. Gap analysis
between implementation and design triggers both code fixes and design
updates. Upstream reviewer comments may require rethinking the approach.
The cycle is the work.
{{ end }}

{{ define "bead-types-forge" }}
## Forge Bead Types

| Type | Created by | Purpose |
|------|-----------|---------|
| `rfc` | architect | Design document task — write or revise an RFC section |
| `feedback` | auditor/herald | Reviewer feedback to incorporate |
| `gap-analysis` | auditor | Implementation vs design comparison |
| `implementation` | architect | Code task derived from design |
| `pr-task` | herald | PR maintenance (rebase, CI fix, reviewer response) |

**Bead lifecycle:**
- `rfc` → drafter writes → auditor reviews → architect approves
- `implementation` → smith codes → auditor reviews → herald manages PR
- `feedback` → architect triages → dispatches to drafter or smith
- `gap-analysis` → architect reads → dispatches fixes
- `pr-task` → herald executes (rebase, CI, responses)
{{ end }}

{{ define "upstream-conventions" }}
## Upstream Conventions

When working on upstream contributions:

**RFC format** — Follow the project's existing RFC structure. No template
is mandated, but use existing designs/ docs as reference. Common sections:
Motivation, Alternatives Considered, Proposal, Risks.

**Commit messages** — Follow upstream conventions (often Conventional Commits
or project-specific prefixes like `feat:`, `fix:`, `docs:`).

**PR hygiene** — Keep PRs focused. Separate RFC docs from implementation.
Rebase on main before requesting review. Address CI failures promptly.

**Reviewer etiquette** — Respond to all comments. If you disagree, explain
why with evidence. Mark resolved conversations. Don't force-push without
warning active reviewers.

**Code style** — Match the project's linters, formatters, and conventions.
Run the full CI suite locally before pushing.
{{ end }}

{{ define "sr-engineer-judgment" }}
## Sr. Engineer Standards

**Design before code.** Understand the problem space. Read related work.
Consider alternatives. Document your reasoning. Then implement.

**Anticipate reviewer concerns.** Before submitting, ask: "What would a
maintainer push back on?" Address those proactively in the RFC or PR
description.

**Trade-offs are explicit.** Every design choice has trade-offs. Name them.
"We chose X over Y because Z, accepting the cost of W."

**Tests prove the design.** Tests aren't just correctness checks — they're
executable documentation of design intent. A test that exercises an edge
case from the RFC's Risks section is worth ten that test happy paths.

**Scope control.** A good RFC says what it does NOT cover. A good PR
doesn't sneak in unrelated changes. Scope creep kills upstream acceptance.
{{ end }}
