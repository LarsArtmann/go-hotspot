# go-hotspot — Agent Guide

Go CLI that ranks source files by **complexity × git churn** (Tornhill "Your
Code as a Crime Scene" methodology). Zero CGo.

**Build requirement:** `GOEXPERIMENT=jsonv2` must be set (required by go-output
dependency). The Nix devShell and CI workflow set this automatically; for manual
builds use `GOEXPERIMENT=jsonv2 go build ./...`.

## Commands

A `flake.nix` provides reproducible builds. Raw `go` commands also work.

```bash
GOEXPERIMENT=jsonv2 go build ./...    # build (must pass — LSP caches lie, builds don't)
GOEXPERIMENT=jsonv2 go test ./...     # run tests (all pass)
go test ./... -race -gcflags=all=-l   # race tests (-l works around a toolchain bug seen on 1.26.5; workaround kept)
GOEXPERIMENT=jsonv2 go vet ./...      # vet (passes clean)
golangci-lint run ./...               # lint (.golangci.yml config present, 0 issues)
gofumpt -w .                          # format
scripts/measure-fleet.sh <binary> [count] [repos-dir]   # fleet score scale (TSV)
scripts/summarize-fleet.sh <measure.tsv>                     # distribution + band counts
scripts/language-scale.py <binary> <repo>...                # per-language cyc/100 SLOC # fleet scale measurement
GOEXPERIMENT=jsonv2 go run ./cmd/go-hotspot  # run locally
go install ./cmd/go-hotspot           # install binary
goreleaser release --snapshot --clean # test release build locally
```

Nix equivalents:

```bash
nix run .#build    # go build
nix run .#test     # go test -race -gcflags=all=-l
nix run .#lint     # golangci-lint run ./...
nix run .#format   # gofumpt -w .
nix run .#vet      # go vet ./...
nix develop        # dev shell with go, golangci-lint, gofumpt, goreleaser
```

Go 1.27 (go.mod: `go 1.27`). Module: `github.com/larsartmann/go-hotspot`.

## Architecture — linear pipeline

Data flows one direction through five packages; `main.go` orchestrates:

```
git.Collect  →  complexity.Analyze (per file)  →  hotspot.Score  →  hotspot.Coupling  →  hotspot.Insights  →  report.Render (+ report.RenderFunctions if --functions)
```

| Package                  | Responsibility                                                                                                                                               |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `cmd/go-hotspot/main.go` | Flag parsing, filter logic, pipeline orchestration. 23 tests (including integration tests with real git repos).                                              |
| `internal/git`           | Runs `git -c core.quotePath=false log --numstat --no-merges -M ...` with LC_ALL=C, parses into `FileChurn` + coupling data. Context-cancelable.              |
| `internal/complexity`    | SLOC, indentation, and cyclomatic complexity (Go: true go/ast; other languages: keyword-based McCabe estimate).                                              |
| `internal/hotspot`       | Normalization-based scoring (`Score`) + temporal coupling (`Coupling`) + actionable insights (`Insights`).                                                   |
| `internal/report`        | Output rendering: table, markdown, csv, json, dot, mermaid, d2. Graph formats (DOT/Mermaid/D2) use go-output for coupling visualization. Golden-file tested. |
| `internal/errors`        | Domain-specific typed errors built on `go-error-family`. BSD exit codes + What/Why/Fix/WayOut message templates.                                             |

All packages are `internal/` — go-hotspot is a CLI tool, not an importable library.
The library API is module-internal; a public API is a ROADMAP item. See `examples/`
for usage patterns that work within the module.

## Key design decisions & gotchas

### Git parsing uses a custom `@@@` commit delimiter

`collector.go` runs
`git -c core.quotePath=false log --numstat --no-merges -M --pretty=tformat:@@@%H|%aI|%aN|%s`
with `LC_ALL=C`. The `@@@` prefix (const `commitPrefix`) marks commit boundaries
in the numstat stream. `%aN` is the mailmap-resolved author name (one person
under two names counts once), the subject rides along as a fourth
`|`-separated field (split with `SplitN(..., 4)`, so pipes inside subjects
survive), and `core.quotePath=false` keeps non-ASCII paths readable (paths git
still quotes are unquoted by `unquotePath`). Never change this without
updating both the format string and the parser.

### Coupling has a mega-commit guard

`maxCouplingFiles = 30` (collector.go): commits touching more than 30 files are
excluded from coupling entirely (mass renames and formatting sweeps would
otherwise create noise): they add no `CommitsWith` entries and do not
increment `FileChurn.CouplingRevs`, so the degree's numerator and denominator
come from the same revision set. Churn stats are still counted; only coupling
is skipped.

### Cyclomatic total math

File-level cyclomatic starts at 1, then `total += cyc - 1` per function (each
function contributes its decision points, not its base). A file with one
`if`-free function has cyclomatic = 1.

### Non-Go cyclomatic is a keyword-based McCabe estimate, not indentation

Only Go gets true McCabe via `go/ast` (bodyless FuncDecls, e.g. assembly
implementations, are skipped; a `select`'s bare `default` case adds nothing,
matching `switch`). Every other language gets `estimateCyclomatic`: 1 plus
per-language decision-point keywords/operators on non-comment lines
(`decisionPointRe`, C-family default for unknown languages). Comments are
detected language-aware via `lineCommentPrefix` (Python `#`, Lua `--`, ...)
with `/* */` block tracking for the slash-comment family. This replaced the
old `indentation/4 + 1` formula, which put JS/TS at 6-8x Go's complexity per
line. The separate indentation metric still exists (`--complexity
indentation`, `tabWidth = 4`); it just no longer feeds cyclomatic.

### `tabWidth = 4`

Tabs are counted as 4 spaces for indentation complexity. This is hardcoded.

### Score scale: max-normalized product in [0, 1]

`normalizedProduct` computes `hotspot = (cx/maxCx) × (ch/maxCh)`. The maxima
are taken over files that have BOTH complexity > 0 and churn > 0, so a
branch-free bundle or a pure rename (zero churn) cannot squash the scale;
division by zero (empty/all-zero project) returns 0. Scores stay in [0, 1]
but are NOT sum-normalized anymore: the scale does not shrink as files are
added. The ranking is identical to the old sum-normalized ranking. The
worst file always scores close to 1.0, so the `--fail-above`/`--fail-risk`
gates do not test the max score: they count the files at or above the
threshold and exit 2 when more than `--fail-max-files` (default 10) are
allowed.

The churn trend factor was removed: recency is applied exactly once, by the
churn metric (`--recency` half-life). `trend_factor` remains in the JSON as a
constant 1 so schema-1 consumers keep decoding; drop it when `schema_version`
goes to 2.

`RiskBand` classifies as a **percentage of the max score** in the result set
(critical at 66%, high at 33%, medium at 10%, low below), i.e. relative bands
with no "stable" label and no trend cap. By contrast, the `--fail-risk`
constants (`failRiskCritical` 0.66, `failRiskHigh` 0.33, `failRiskMedium`
0.10, `failRiskLow` 0.03) are ABSOLUTE on the max-normalized scale and must
stay in sync with README's `--fail-risk` row.

### Coupling formula (code-maat)

`degree = sharedCommits / avg(revsA, revsB) × 100` with the true mean (no
ceil; code-maat applies `math/ceil` only to its displayed average-revs
column). The revs are `FileChurn.CouplingRevs`: commits with at most
`maxCouplingFiles` (30) files, the same set the shared counts come from.
A pair is reported when shared commits reach `MinSharedCommits` (default 5),
the pair's average revision count reaches `MinRevs` (default 5, flag
`--coupling-min-revs`; code-maat's `within-threshold?` gates on the
average, not on each side), and the degree reaches `MinDegree` (default 30%).
`CommitsWith` stores each pair once, under the lexicographically smaller
path, so the `Coupling` loop reads every pair in one direction only.

### Generated/test file filtering lives in `main.go`, not the packages

`fileFilter`, `isGenerated`, `isGeneratedContent`, `generatedSuffixes`, and
`resolveExts` (the `--ext auto` profile) are all in `cmd/go-hotspot/main.go`.
Generated detection is twofold: suffix-based (`.gen.go`, `_gen.go`, `.pb.go`,
`.pb.gw.go`, `.templ.go`) and content-based (scans for `// Code generated ...
DO NOT EDIT` header). `vendor/` is always excluded. The internal packages are
filter-agnostic — filtering happens by deleting from `history.Files` before
scoring.

### Repository root: the process chdirs before analysis

The first positional argument is the repository to analyze; `enterTarget`
validates it, `git.Root` resolves its working-tree toplevel (`git rev-parse
--show-toplevel`), and the process chdirs into that ROOT before `git.Collect`,
so everything downstream (git, complexity reads, report paths) stays relative
to the root. Running from a subdirectory therefore analyzes the whole
repository, exactly like a run from the root (the old behavior returned an
empty report and blamed files that "no longer exist on disk"). `--paths`
prefixes are root-relative too. A relative `--output` is resolved to an
absolute path first so the report lands where the user invoked the tool.
Extra positional args and missing/non-directory targets exit 1 (`CLIUsage`).

### Pipeline order: list filters run before scoring and coupling

`pruneHistory` applies `--min-commits` and `--author` to `history.Files`
BEFORE `hotspot.Score` and `hotspot.Coupling`, so the hotspot table and the
coupling table describe the same file set and scores are normalized over
exactly the reported files. An analysis window with no surviving commits
returns the typed `GitNoCommits` error instead of an empty report.

Enum-flag validation (`validateFlagChoices`) runs even earlier, before
git or the filesystem is touched, so a typo names the flag (exit 1) instead
of surfacing `git.not_installed`. The Nix sandbox build has no `git` binary
and relies on this order.

### Insights are set-relative, with a distributional minimum

`hotspot.Insights` mirrors `RiskBand`'s philosophy: everything is relative to
the analyzed result set, never absolute. Quartile-based rules (churn≠complexity,
bus factor, stale hotspots) require `quartileMinFiles = 8` samples — quartiles
on fewer files are noise. Bus factor only fires when at least one file has
multiple authors (solo repos stay quiet). Test files are excluded from
churn-anomaly rules. `churnQuartiles`/`cyclomaticQuartiles` return
`(q1, median, q3)` — two q1-bound-as-q3 destructuring bugs were caught by
tests; keep that order in mind.

### Score display vs score storage are deliberately different

Table/markdown render SCORE as 0–100 relative to the max (`fmtScoreRel`),
agreeing with the relative risk bands. CSV/JSON store the raw normalized score.
`--fail-above`/`--fail-risk` stay absolute-raw. Don't unify these three scales —
they serve different consumers (human display, machine data, CI gates).

### Missing-from-disk history files are a count, not warnings

Files in git history that no longer exist on disk (deleted/renamed in-window)
are expected in every repo. `analyzeFiles` classifies `errors.Is(err,
fs.ErrNotExist)` misses into one summary line; real analysis failures keep
per-file warnings; `--verbose` names every skipped path. Large repos have
hundreds of these — never reintroduce per-file stderr noise.

### Enum flags are validated, not defaulted

`validateFlagChoices` rejects unknown `--format`/`--sort`/`--complexity`/
`--churn`/`--fail-risk` values with a usage error listing valid values
(including aliases). The `valid*` slices must stay in sync with the `Parse*`
functions' alias sets — when adding an alias, update both.

### JSON numeric zero omission needs `omitzero` on Go 1.26.7+

`encoding/json/v2`'s `omitempty` no longer omits numeric zero; use `omitzero`
(see `Summary.HalfLifeDays`).

## Known issues

- **Race-detector linker bug (historical, toolchain 1.26.5)**: `go test -race`
  panicked with `inlined function cmp.Compare[go.shape.int64] missing func info`
  (the `cmp.Compare` comes from the stdlib, not our code). The `-gcflags=all=-l`
  workaround (disable inlining during race builds) is kept; it is a Go toolchain
  bug, not a code issue.
- **Lint passes clean** — `golangci-lint run ./...` reports 0 issues. The
  `.golangci.yml` profile is intentionally strict. New code must maintain this.
  (During the v0.3.0 work the two long-standing gocognit warnings on
  `parseNumStat` and `Sort` were eliminated by extracting `flushCoupling` and
  `lessByOrder` — refactor, don't suppress, when a finding appears.)
- **Build cache wedging**: the shared GOCACHE can misreport "no space left on
  device" on a corrupted entry; `go clean -cache` clears it (space/inodes are
  not actually exhausted).

## Conventions

- **Two external deps: `go-error-family` + `go-output`** — `go-error-family` provides
  typed errors; `go-output` (root + graph + d2 sub-modules) provides Graph types and DOT/Mermaid/D2
  rendering for coupling visualization. Both are Lars's libraries. `go-output` requires
  `GOEXPERIMENT=jsonv2` (set in flake.nix devShell and CI workflow).
- **iota enums + `Parse*` functions** for all flag-driven choices (`Format`,
  `ComplexityMetric`, `ChurnMetric`, `SortOrder`). Follow this pattern for new
  flag-selectable options. Named constant thresholds for flag values
  (`failRiskCritical`, `failRiskHigh`, etc.) — no magic numbers in flag parsers.
- **`--functions N` triggers a separate `report.RenderFunctions` call** after
  `report.Render`. Both respect the `--format` flag (table, markdown, csv, json).
  Function results use `hotspot.FunctionResult` + `hotspot.RankFunctions()`,
  which splits the file's hotspot by each function's decision points
  (`func_cyc - 1` over the file's total decision points; a file without any
  splits it equally).
- **`--format dot`, `--format mermaid`, and `--format d2` render ONLY the coupling graph** (no hotspot
  table, no header). These formats use go-output's `Graph` type + `graph.WriteDOT` /
  `graph.WriteMermaid` dispatchers. Empty coupling pairs produce no output. The DOT
  graph renders as undirected (`graph`, not `digraph`) with left-to-right layout
  (`rankdir=LR`); Mermaid uses `flowchart TD`; D2 uses `direction: right`.
- **Table-driven tests** throughout. Test helpers use `t.Helper()`.
- **Package doc comments** explain the methodology and "why," not just "what."
- **`report.Render` and `report.RenderFunctions` return `error`** — all write errors propagate to the caller.
  Renderers use `strings.Builder` + `fmt.Sprintf` for batched output (Builder writes
  cannot fail), then a single `io.WriteString` to the real writer with error check.
  Tabwriter functions use a `strings.Builder`-backed tabwriter, check `Flush`, then
  write the aligned output. Function rendering uses a `jsonFunction` DTO (mirrors
  `hotspot.FunctionResult`) following the same DTO pattern as `jsonHotspot`.
- **Errors use `go-error-family` typed errors** (`internal/errors` package) — every
  error site wraps via a domain constructor (`errors.GitNotARepo`, `errors.AnalysisRead`,
  etc.) that assigns a Family (Rejection, Infrastructure, Corruption) and BSD exit code.
  `main()` calls `errors.HandleError(err)` once, which renders a What/Why/Fix/WayOut
  template to stderr and returns the exit code. Never use bare `fmt.Errorf` for user-facing
  errors — use the appropriate `internal/errors` constructor.
- **DTO structs in `report/` intentionally duplicate domain types** (`jsonHotspot`
  mirrors `hotspot.Result`, etc.). Serialization types need JSON tags and string
  dates; domain types use Go conventions. Lint tools suggesting "mixins" or
  consolidation are rejected — this separation is correct design.
- See `DESIGN.md` for the full data model, competitive analysis, and v1/v2 scope.
- See `README.md` for the complete flag reference and library usage example.

## BuildFlow triage (branching-flow)

All 49 findings reviewed and **rejected** with rationale:

| Rule                | Count | Verdict | Rationale                                                                                                                                                  |
| ------------------- | ----- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `NIL_POINTER_DEREF` | 29    | Reject  | False positives — flags `*flag.String()` dereferences. Go's `flag` package guarantees non-nil pointers after `Parse()`.                                    |
| `PHANTOM_TYPE`      | 15    | Reject  | Branded types for primitive counts (`Commits`, `SLOC`, `Cyclomatic`) would break natural arithmetic (`Added + Deleted`) for marginal safety in a CLI tool. |
| `COMPOSITION_mixin` | 3     | Reject  | DTO duplication is intentional (see above). `History`/`Summary` field overlap is deliberate decoupling — `report` must not import `git`.                   |
| `DUPLICATE_TYPE`    | 2     | Reject  | Same as mixin — `jsonCoupling` intentionally mirrors `CouplingPair` for JSON serialization with string dates.                                              |
