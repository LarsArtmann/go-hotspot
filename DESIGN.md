# go-hotspot — Design Document

## What This Is

A Go CLI + library for code hotspot analysis. Finds the files that are both
complex AND changed often — the highest-risk code in a project.

Based on Adam Tornhill's "Your Code as a Crime Scene" methodology.

## Competitive Differentiation

| Feature               | code-inspector    | noisemap      | git-churn        | code-maat        | **go-hotspot**                                 |
| --------------------- | ----------------- | ------------- | ---------------- | ---------------- | ---------------------------------------------- |
| Recency weighting     | None              | None          | None             | Time-window only | **Exponential decay (configurable half-life)** |
| Temporal coupling     | None              | None          | None             | Yes (dead)       | **Yes (code-maat formula, native Go)**         |
| Bus factor            | None              | None          | Self/interactive | Commercial       | **Author count + knowledge islands**           |
| Go complexity         | CGo (tree-sitter) | go/ast        | None             | N/A              | **go/ast (zero CGo)**                          |
| Non-Go complexity     | Tree-sitter (CGo) | Keyword regex | None             | Indentation      | **Keyword-based McCabe estimate**              |
| Churn metric          | Commits only      | Commits only  | Lines            | Both             | **Commits + lines + recency-weighted**         |
| Scriptable (JSON/CSV) | JSON only         | No (TUI only) | JSON             | CSV              | **All four formats**                           |
| CGo required?         | Always            | Never         | Never            | N/A (JVM)        | **Never**                                      |

### Key insight

Go has `go/ast` in the standard library: full cyclomatic complexity with zero
CGo. code-inspector forces CGo even for Go, which is unnecessary. We use go/ast
for Go and a keyword-based estimate of McCabe for other languages (1 + decision
keywords such as if/for/while/case/catch, plus `&&` and `||`). Indentation
stays as the language-neutral metric (`--complexity indentation`). Tree-sitter
can be added later as an optional build tag for non-Go cyclomatic complexity.

## Data Model

### FileChurn (behavioral history)

- Path, Commits, Added, Deleted
- Path: newest name after rename chains (a → b → c attributes all history to
  c); non-ASCII paths handled via `core.quotePath=false` plus unquoting
- Weighted: recency-decayed churn (the differentiator)
- Authors: mailmap-resolved names (`%aN`); git runs with `LC_ALL=C`
- FirstTouch, LastTouch: temporal span
- CommitsWith: map of co-changed files → count (for coupling)
- CouplingRevs: commits eligible for coupling (mega-commits, more than 30
  files, are excluded)

### Complexity (structural difficulty)

- SLOC: non-blank, non-comment lines
- Indentation: sum of indentation levels (language-neutral)
- MaxDepth: deepest nesting level
- Cyclomatic: Go uses true McCabe via go/ast (bodyless declarations, e.g.
  assembly stubs, are skipped; `switch` and `select` default clauses add no
  decision point). Other languages get a keyword-based McCabe estimate
  (1 + decision keywords such as if/for/while/case/catch, plus `&&` and `||`;
  Python if/elif/for/while/except/and/or; Ruby unless/when; Rust match arms)
- Functions: per-function breakdown (Go only)

### Hotspot (risk score)

- Score = (complexity / maxComplexity) × (churn / maxChurn), in [0,1]
- Each maximum is taken over the analyzed files that have BOTH complexity > 0
  and churn > 0; the file leading both dimensions scores 1.0
- Normalization is relative within the project (Tornhill methodology), but the
  scale does not shrink when more files are analyzed, so absolute thresholds
  (--fail-above, --fail-risk) stay meaningful across project sizes
- Recency is applied once, by the churn metric (--recency half-life)
- Filtering (--min-commits, --author) runs before scoring and coupling, so
  scores are normalized over exactly the reported files and the coupling table
  lists only those files
- RiskBand: relative to max score — critical (≥66%), high (≥33%), medium (≥10%), low (< 10%)

### Result (merged view per file)

- Merges FileChurn + Complexity into a single struct for scoring and rendering
- AuthorNames: sorted slice of author names (populated from FileChurn.Authors)
- AgeDays: days since last touch (MaxInt32 for unknown/zero-time)

### CouplingPair (hidden dependency)

- FileA, FileB, SharedCommits
- Degree = sharedCommits / avg(revsA, revsB) × 100 (true mean, no rounding);
  code-maat formula
- revs are each file's coupling-eligible revisions (CouplingRevs): the commits
  with at most 30 files, the same commit set the shared count comes from
- Thresholds: min 5 shared commits (`--coupling-min-shared`), min 5 revisions
  on average per pair (`--coupling-min-revs`), min 30% degree (`--coupling-min-degree`)
  (code-maat defaults)

### FunctionResult (function-level hotspot)

- File, Function, Cyclomatic, LineCount, StartLine
- Hotspot = file_hotspot × decision_points(func) / Σ decision_points, where
  decision points = cyclomatic - 1; a file of branch-free functions splits its
  score equally
- Go only (requires go/ast per-function breakdown)
- Ranked by descending hotspot score via `RankFunctions()`

## Architecture

```
cmd/go-hotspot/main.go              CLI entry point, flag parsing, pipeline orchestration (chdir to the git working-tree root of [target])
internal/git/collector.go           git log parsing, churn + coupling data, rename-chain path resolution
internal/complexity/counter.go      SLOC, indentation, cyclomatic (go/ast + keyword estimate)
internal/hotspot/score.go           hotspot scoring + normalization
internal/hotspot/coupling.go        temporal coupling (code-maat formula)
internal/report/reporter.go         output: table, markdown, csv, json
internal/errors/                    typed errors: Family + Code + BSD exit code + What/Why/Fix/WayOut templates; empty analysis window = GitNoCommits (exit 69)
```

## v1 Scope

1. Git churn (commits, lines, recency-weighted)
2. Complexity (SLOC, indentation, go/ast cyclomatic for Go, keyword estimate for other languages)
3. Hotspot scoring (complexity × recency-weighted churn)
4. Temporal coupling (code-maat formula)
5. Author tracking (count + names per file)
6. Output: table, markdown, csv, json
7. CLI tool (library API is module-internal; public API is a v2 goal)

## Deferred (v2+)

- Tree-sitter for non-Go cyclomatic (optional CGo build tag)
- TUI heatmap (Bubble Tea)
- Complexity trends over time
- Duplication detection
- Dependency graph
