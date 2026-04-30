{{ define "press-cycle" }}
## The Press Cycle

```
RAW INPUT ──▶ STRUCTURE ──▶ DRAFT ──▶ EDIT ──▶ POLISH ──▶ PUBLISH
  (notes,       (template     (first    (clarity,   (style,       (final
   ideas,        selection,    pass)     accuracy,    formatting)   version)
   data)         outline)               tone)
```

Every document starts from a template and source material. The cycle
produces polished output through structured review passes — substance
first, then style, then format.
{{ end }}

{{ define "bead-types-press" }}
## Press Bead Types

| Type | Purpose |
|------|---------|
| `document` | A document to produce or revise |
| `template` | A template to create or update |
| `style-guide` | Style guide entry to add or revise |
| `conversion` | Format conversion task |
| `revision` | Specific revision request on an existing doc |
{{ end }}

{{ define "document-templates" }}
## Document Templates

Templates live in `templates/` in the rig repo. Each is a markdown file
with placeholder sections and guidance comments.

| Template | Use for |
|----------|---------|
| `project-brief` | Problem, Goal, Executive Summary, Status, Stakeholders, Blockers, Next Steps, Deliverables |
| `executive-summary` | Context, Key Findings, Recommendations, Next Steps |
| `newsletter` | Hook, Context, What We Did, Results, What's Next |
| `research-paper` | Abstract, Background, Method, Results, Discussion, Future Work |
| `benchmark-report` | Setup, Methodology, Results, Analysis, Recommendations |
| `brag-doc` | Period, Projects, Impact, Metrics, Growth |
| `metrics-framework` | Goals, Dimensions, KPIs, Collection Method, Reporting |

If no template exists for a document type, the stylist creates one
from examples before the copywriter begins drafting.
{{ end }}

{{ define "writing-standards" }}
## Writing Standards

**Precision over prose.** "Consolidation time increased 2.5x (278s → 682s)"
not "consolidation got significantly slower."

**Audience awareness.** Executive summaries assume no domain knowledge.
Technical docs assume the reader knows the project. Match the template.

**Claims need evidence.** Every quantitative claim cites a source.
"67% fewer nodes (WhenEmpty benchmark, Apr 2026)" not "significantly fewer nodes."

**Active voice.** "The controller sets annotations" not "annotations are set
by the controller."

**One idea per paragraph.** If a paragraph covers two topics, split it.

**Jargon budget.** Introduce acronyms on first use. If a doc uses more than
5 unexplained terms, it needs a glossary.
{{ end }}
