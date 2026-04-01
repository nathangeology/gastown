# Skills System Design

> **Status: Design sketch — feasibility evaluation**
>
> Lightweight capability system for polecats to invoke reusable tools.
> Written 2026-04-01, polecat/capable session (gs-djz).

## Problem

Polecats frequently need to handle non-text formats (docx, pdf, xlsx) or
perform common transformations (format conversion, template filling, structured
extraction). Today each polecat reinvents this with ad-hoc scripts that die
with the session. There's no reuse, no versioning, and no discoverability.

**Triggering use case:** Reading a `.docx` template to extract text for RFC
writing currently requires a bespoke Python snippet every time.

## Design Principles

### Convention Over Configuration

Skills are executable files in known directories with a standard metadata
header. No registry database, no registration step, no daemon.

### Three-Tier Resolution (Same as Formulas)

```
Tier 1: Rig       <rig>/skills/           (project-specific)
Tier 2: Town      ~/gt/skills/            (user/town-wide)
Tier 3: System    <embedded in gt binary> (factory defaults)
```

Most-specific wins. A rig skill overrides a town skill of the same name.
System skills ship with `gt` and cover the universal cases.

### Skills ≠ Plugins

| Dimension | Skills | Plugins |
|-----------|--------|---------|
| Invoked by | Polecats (on demand) | Deacon (on schedule/gate) |
| Lifetime | Synchronous, single call | Dispatched to dogs, async |
| State | Stateless (stdin → stdout) | Wisp-tracked on ledger |
| Purpose | Data transformation | Infrastructure maintenance |

Skills are tools. Plugins are cron jobs. Don't conflate them.

## Invocation

```bash
gt skill <name> [args...]
gt skill read-docx report.docx
gt skill pdf-to-text paper.pdf
gt skill json-to-table data.json --columns name,status
gt skill list                    # discover available skills
gt skill show <name>             # print skill metadata + usage
```

`gt skill <name>` finds the highest-priority executable matching `<name>`,
passes remaining args, and streams stdout/stderr back to the caller.

## Skill Format

A skill is a single executable file (any language) with an optional TOML
metadata header in a comment block:

```bash
#!/usr/bin/env bash
# +++ skill +++
# name = "read-docx"
# description = "Extract plain text from .docx files"
# version = 1
# usage = "gt skill read-docx <file.docx>"
# requires = ["python3", "python-docx"]
# +++ end +++

python3 -c "
from docx import Document
import sys
doc = Document(sys.argv[1])
for p in doc.paragraphs:
    print(p.text)
" "$1"
```

**Metadata fields:**

| Field | Required | Description |
|-------|----------|-------------|
| `name` | yes | Skill identifier (must match filename) |
| `description` | yes | One-line description for `gt skill list` |
| `version` | no | Schema version (default 1) |
| `usage` | no | Usage string for `gt skill show` |
| `requires` | no | Runtime dependencies (informational, not enforced) |
| `tags` | no | Discovery tags (e.g., `["format", "docx", "text"]`) |

**No metadata?** The file is still a valid skill — `name` defaults to the
filename, description to `"(no description)"`.

## Directory Layout

```
~/gt/
├── skills/                          # Town-level skills
│   ├── read-docx                    # User-installed
│   └── json-to-table               # User-installed
├── gastown/
│   └── skills/                      # Rig-level skills (gastown-specific)
│       └── parse-go-test-output
└── internal/skills/                 # System skills (compiled into gt)
    ├── read-docx
    ├── pdf-to-text
    ├── csv-to-table
    └── markdown-fmt
```

System skills are embedded via `go:embed` and extracted to a temp dir on
first use (same pattern as formula TOML files).

## Resolution Algorithm

```
gt skill read-docx report.docx

1. Check <rig>/skills/read-docx        → found? execute, done
2. Check ~/gt/skills/read-docx         → found? execute, done
3. Check system embedded skills         → found? extract + execute, done
4. Error: "skill 'read-docx' not found. Run 'gt skill list' to see available skills."
```

Within a tier, exact name match only. No fuzzy matching, no aliases in v1.

## Implementation: `gt skill` Command

New subcommand in `internal/cmd/`:

```go
// internal/cmd/skill.go

func runSkill(name string, args []string) error {
    path, tier := resolveSkill(name)
    if path == "" {
        return fmt.Errorf("skill %q not found", name)
    }
    return execSkill(path, args)
}

func resolveSkill(name string) (string, string) {
    // Tier 1: rig skills
    if p := filepath.Join(rigDir, "skills", name); isExecutable(p) {
        return p, "rig"
    }
    // Tier 2: town skills
    if p := filepath.Join(townDir, "skills", name); isExecutable(p) {
        return p, "town"
    }
    // Tier 3: system (embedded)
    if data, ok := embeddedSkills[name]; ok {
        tmp := extractToTemp(name, data)
        return tmp, "system"
    }
    return "", ""
}
```

`gt skill list` walks all three tiers, deduplicates by name (highest tier
wins), parses metadata headers, and prints a table:

```
  Name                Tier     Description
  ──────────────────────────────────────────────────────
  read-docx           system   Extract plain text from .docx files
  pdf-to-text         system   Extract plain text from PDF files
  csv-to-table        system   Render CSV as aligned table
  parse-go-test-output rig     Parse go test output into structured results
```

## Starter Skills (System Tier)

Minimal set to ship with `gt`:

| Skill | Input | Output | Implementation |
|-------|-------|--------|----------------|
| `read-docx` | .docx file | plain text (stdout) | python3 + python-docx |
| `pdf-to-text` | .pdf file | plain text (stdout) | python3 + pdfplumber (or pdftotext if available) |
| `csv-to-table` | .csv file or stdin | aligned ASCII table | Go (compiled in) |
| `json-to-table` | .json file or stdin | aligned ASCII table | Go (compiled in) |
| `markdown-fmt` | .md file or stdin | cleaned markdown | Go (compiled in) |

Go-native skills (csv-to-table, json-to-table, markdown-fmt) compile directly
into the binary — no extraction needed, no runtime deps.

Python-based skills require the interpreter + packages. If deps are missing,
the skill prints a clear error: `"requires: python3, python-docx. Install with: pip install python-docx"`.

## Security Considerations

- Skills execute with the polecat's permissions (no elevation)
- Rig and town skills are user-controlled (same trust as any script in the repo)
- System skills are embedded in the signed binary
- No network access by convention (skills are local transformations)
- `gt skill` does NOT install packages — it only runs what's already available

## What This Is NOT

- **Not an MCP server.** Skills are simple executables, not long-running
  protocol servers. If Gas Town later adopts MCP for agent tool use, skills
  could be exposed as MCP tools, but the skill system itself is simpler.
- **Not a package manager.** No `gt skill install`. Users drop executables
  into `skills/` directories. System skills ship with the binary.
- **Not a plugin system.** Plugins are Deacon-scheduled, async, wisp-tracked
  infrastructure tasks. Skills are synchronous polecat tools.

## Open Questions

1. **Stdin piping:** Should `gt skill csv-to-table` accept stdin when no file
   arg is given? Probably yes — standard Unix convention. Each skill decides.

2. **Skill dependencies on other skills:** `gt skill docx-to-markdown` might
   want to call `gt skill read-docx` internally. Allow it? Probably yes —
   skills can invoke `gt skill` recursively. No depth limit in v1 (trust the
   author).

3. **Windows support:** Shebang-based skills won't work on Windows without
   WSL. Go-native skills work everywhere. Acceptable tradeoff for v1?

4. **Skill testing:** Should there be a `gt skill test <name>` that runs
   the skill against sample inputs? Nice-to-have, not v1.

5. **Telemetry:** Emit `gastown.skill.invocations.total` metric? Low priority
   but consistent with the OTEL model.

## Minimal Viable Implementation

The smallest useful version:

1. `gt skill list` — scan directories, print table
2. `gt skill <name> [args]` — resolve + exec
3. `gt skill show <name>` — print metadata
4. 2-3 system skills (csv-to-table, json-to-table as Go-native; read-docx as Python)
5. `~/gt/skills/` and `<rig>/skills/` directories created by `gt install`

Estimated effort: ~200 lines of Go for the command + resolution logic, plus
the individual skill scripts. One polecat session.

## Decision

This design is intentionally minimal. The key question for the Mayor:

**Is the three-tier resolution + executable convention worth building, or
should polecats just use ad-hoc scripts?**

Arguments for building it:
- Discoverability (`gt skill list`) eliminates "how do I read a docx?"
- Reuse across rigs and polecats without copy-paste
- Go-native skills (csv/json/markdown) have zero deps
- Consistent with the formula resolution model (familiar pattern)

Arguments against:
- Polecats can already run any script directly
- Python dep management is a pain point that skills don't solve
- Low usage frequency may not justify the abstraction
