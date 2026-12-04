# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.0] - 2026-12-03

### Added

- **`risk` field in JSON and CSV** (per-file band: critical/high/medium/low, relative to the max score). Consumers no longer re-derive band thresholds from the max hotspot themselves.
- **`--coupling-min-revs <int>`** (default 5), code-maat's separate `--min-revs` option: minimum average revisions of a pair before it is reported. Previously conflated with `--coupling-min-shared`.
- **`scripts/summarize-fleet.sh`** and **`scripts/language-scale.py`**: summarize a fleet measurement and compare per-language complexity scale.
- **`scripts/measure-fleet.sh`** (`<binary> [count] [repos-dir]`): measures the hotspot score scale across local fleet repositories and prints per-repo max score and risk-band distribution.
- **Runs from a repository subdirectory** now analyze the whole repository: the working-tree root is resolved (`git rev-parse --show-toplevel`) and entered before collection, replacing the old empty-report behavior.
- **Rename-chain history**: `a → b → c` renames are followed to the newest path, so commits from before a rename count for the file that exists today.
- **Non-ASCII paths**: git runs with `core.quotePath=false` and any still-quoted paths are unquoted, so paths like `café.go` are analyzed instead of silently dropped.
- **Mailmap-resolved author names** (`%aN`): one person committing under two names counts as one author.
- **Empty analysis window** returns the typed `GitNoCommits` error instead of an empty "(no files match the current filters)" report.

### Changed

- **Hotspot score is max-normalized**: `hotspot = (cx/maxCx) × (ch/maxCh)` replaces sum normalization. The scale no longer shrinks with file count (fleet max score ranged 1e-05 to 0.36 before, 0.16 to 1.0 after); the ranking is unchanged.
- **Churn trend factor removed**: recency is applied once, by `--recency` (weighted churn). `trend_factor` stays in the JSON as a constant 1 so schema-1 consumers keep decoding.
- **CI gate is count-based**: `--fail-above`/`--fail-risk` exit 2 only when more than `--fail-max-files` files reach the threshold (new flag, default 10). `--fail-risk` band values stay critical 0.66, high 0.33, medium 0.10, low 0.03 (absolute, kept in sync with README).
- **Coupling degree uses the true mean and coupling-eligible revisions**: `degree = shared / avg(revs) × 100` (no ceil), where revs count only commits touching at most 30 files, matching code-maat.
- **Non-Go cyclomatic is a keyword-based McCabe estimate** (decision-point keywords per language) instead of the indentation formula, which scored JS/TS 6-8x Go per line.
- **Function shares use decision points**: `--functions` distributes a file's hotspot by each function's cyclomatic minus its base path, so per-function scores sum to the file's score.
- **`--min-commits` and `--author` are applied before scoring and coupling**, so both tables describe the same file set and scores are normalized over exactly the reported files.
- **Churn-concentration insight reports a fixed ten files** instead of a "top 5% (min 3)" share that grew with repository size.

### Fixed

- **CI gate always failed**: with max-normalized scores the top file scores 1.0, so `--fail-above`/`--fail-risk` on the max score failed every repository; the gate now counts files reaching the threshold.
- **Unknown `--format`/`--sort`/`--complexity`/`--churn`/`--fail-risk` values reported `git.not_installed` (exit 69)** when git was absent or the target was not a repository: enum flags are now validated before git or the filesystem is touched, so the usage error names the flag (exit 1). This also un-broke the Nix sandbox build.
- **Panic on bodyless Go function declarations** (assembly-implemented functions have no AST body).
- **`select` with only a `default` case no longer adds phantom complexity**, consistent with `switch`'s `default` handling.
- **`isCommentLine` misclassification**: `*p = x` and `#include` lines are no longer treated as comments (SLOC undercount).
- **CSV `hotspot` printed 0.000000 for most rows** in larger repositories (an artifact of the sum-normalized scale).
- **templ.go lint failures in CI** (unused `strings.HasPrefix` result, named returns).
- **Misleading "file(s) no longer exist on disk" when invoked from a subdirectory**: fixed by repository-root resolution; the message no longer blames the repository for a path bug.

## [0.4.0] - 2026-10-09

### Added

- **`--exclude-message <regex>`** — excludes commits whose subject matches the regex from EVERY metric (churn, coupling, commit counts, analysis window). Built for auto-commit daemon noise: 17% of the overview repo's history is `chore: auto-commit` cadence, which dominated churn rankings until filtered. Pair with pma's `Daemon: true` trailer era (`^chore: auto-commit|^Daemon: true` covers both message shapes)
- **Dedicated `.templ` analysis** — markup nesting is presentation, not branching: indentation/nesting metrics now count only Go-logic lines (top-level Go, `script` bodies, markup control flow) and cyclomatic complexity counts Go decision points on control-flow-shaped lines. Measured on overview's `project_detail.templ`: CYC 1477 → 64, rank #1 critical → low. `--ext auto` includes `.templ` with this handling
- **`schema_version` in JSON output** — the `--format json` report pins its wire contract (`schema_version: 1`) so downstream consumers (overview's hotspot source) can reject unknown shapes instead of silently misdecoding; a contract test freezes the exact key sets of every JSON object

### Fixed

- **Subjects containing `|` no longer corrupt commit parsing** — the internal git-log marker carries the commit subject as a fourth `|`-separated field, split with `SplitN(..., 4)` so pipes inside subjects stay intact

## [0.3.0] - 2026-09-14

### Added

- **Actionable insights section**: every report ends with `─ insights ─` (terminal) / `## Insights` (markdown) / an `insights` array (JSON) that converts rankings into recommended actions — churn concentration (top 5% of files vs share of churn), churn-without-complexity noise, stable-complex files to add tests before touching, single-maintainer hotspots (fires only when the repo has multi-author files), stale top-ranked hotspots, and coupling advice for the tightest co-change pair. `--no-insights` hides it.
- **Target directory argument**: `go-hotspot ~/projects/my-repo` analyzes that repository; extra positional arguments are rejected with a usage error instead of being silently ignored (which previously analyzed the wrong repository). Relative `--output` paths resolve against the caller's directory.
- **Readable score scale**: table/markdown output shows SCORE as 0–100 relative to the worst file (top = 100.0), agreeing with the RISK labels; CSV/JSON keep raw normalized scores.
- **`--ext auto`**: curated multi-language code profile (Go, JS/TS, Python, Rust, Java, templ, Svelte, Vue, Elixir, …) that excludes docs, config, and lockfiles. Default stays `.go`.
- **`--verbose`**: prints every skipped file; by default files deleted from disk (but present in git history) are summarized in a single count line instead of hundreds of warnings.
- Strict validation for `--format`, `--sort`, `--complexity`, `--churn`, `--fail-risk`: typos exit with a usage error listing valid values instead of silently falling back to defaults.
- Insights engine with rule tests + render tests + golden coverage (`table-insights`, `json-insights`) in `internal/hotspot/insights.go` and `internal/report`.

### Fixed

- **JSON `half_life_days` no longer emitted as `0`** when recency decay is disabled: Go 1.26.7's `encoding/json/v2` requires `omitzero` (not `omitempty`) to omit numeric zeros. The stale JSON golden failure this surfaced pre-dated this change (verified at the session-start commit).

## [0.2.0] - 2026-08-11

### Added

- **Graph output formats for temporal coupling**: `--format dot`, `--format mermaid`, and `--format d2` render the coupling graph using `go-output` (DOT/Mermaid/D2 renderers). DOT renders as an undirected graph with left-to-right layout; Mermaid uses `flowchart TD`; D2 uses `direction: right`. Graph formats render only the coupling graph (no hotspot table or header).
- `go-output` dependency (root + graph + d2 sub-modules) for Graph types, builders, and DOT/Mermaid/D2 rendering
- `FormatDOT`, `FormatMermaid`, `FormatD2` enum values + `ParseFormat` support for `"dot"`, `"graphviz"`, `"mermaid"`, `"d2"`
- Golden-file tests for all three graph formats + unit tests for `RenderCouplingD2`, `RenderGraphEmptyPairs`, `ParseFormatGraph`
- `GOEXPERIMENT=jsonv2` set in `.goreleaser.yml` env, `flake.nix` buildGoModule + devShell + all apps, and CI workflow (required by `go-output`'s `encoding/json/v2` import)
- README install instructions: pre-built binary, `go install` (with GOEXPERIMENT note), and Nix options

### Fixed

- `flake.nix` buildGoModule: `CGO_ENABLED` and `GOEXPERIMENT` moved from direct derivation attributes to `env` attrset (fixes `nix build .`)
- `flake.nix` vendorHash updated from `null` to real SRI hash (was stale since adding `go-output` dependency)
- `flake.nix` version bumped from `0.1.0` to `0.2.0` to match latest git tag
- `.goreleaser.yml`: added `GOEXPERIMENT=jsonv2` to build env (release builds failed without it)
- AGENTS.md: corrected stale "~200 golangci-lint warnings" to "0 issues" (was fixed in a prior session)
- Typed error system via `internal/errors` package, built on `go-error-family` — 12 domain-specific error constructors with BSD sysexits.h exit codes (0, 1, 2, 65, 69, 70) and user-facing What/Why/Fix/WayOut message templates rendered to stderr (`31d6acb`)
- Git error classification: `classifyGitError()` inspects cause + stderr to pick the most specific error code (not-installed, not-a-repo, bad-revision, no-commits, generic failure) (`31d6acb`)
- `--functions N` flag for function-level hotspot ranking (Go only) — ranks individual functions by approximate hotspot score (`file_hotspot * func_cyc / file_cyc`) (`5aebbfc`)
- `--fail-risk critical|high|medium|low` flag — fail with exit code 2 if max hotspot exceeds a named risk band threshold (`7b42638`)
- `--no-header` flag — suppress summary header for script piping (`7b42638`)
- `--since-version TAG` flag — resolve a git tag to a date and use it as the analysis window start (`f968d8f`)
- `report.RenderFunctions()` — renders function-level rankings in all 4 output formats (table, markdown, CSV, JSON), eliminating the rendering split-brain
- `hotspot.FunctionResult` type + `RankFunctions()` — function-level hotspot scoring
- `git.ResolveTag()` — resolves a git ref to an ISO timestamp for tag-based analysis windows
- End-to-end exit code integration tests (4 codes: 0, 1, 2, 69), CLI flag integration tests (`--output`, `--min-commits`, `--author`, `--no-header`, `--fail-risk`, `--functions`, `--since-version`)
- Golden stderr tests for all 12 error code templates via `HandleErrorWithConfig`
- Coupling edge-case tests (empty history, max pairs, sort order, missing file, 30-file mega-commit guard boundary)
- Property tests: score always in [0, 1], coupling degree in [0, 100], function hotspots sum to ≤ parent
- Fuzz tests: `FuzzClassifyGitError`, `FuzzParseCommitMarker`, `FuzzParseFailRisk`
- `BenchmarkCoupling` — 100 files, 10 co-changes each
- `BenchmarkRenderFunctions` — 1000 functions in table format
- SECURITY.md and CODE_OF_CONDUCT.md community health files (`ac8cdcc`)
- erraudit compliance — 0 violations in CI mode. `//nolint:erraudit` directives with documented rationale for known false positives (`bade91c`)
- Comprehensive lint profile in `.golangci.yml` with wrapcheck, varnamelen, mnd, tagliatelle, cyclop, and exhaustive linters (`e954c95`)
- Structured logging via `slog`: `errors.SetLogger(*slog.Logger)` wires a handler that receives a self-contained record (family, code, exit_code, context.*) on every `HandleError` call; `main()` installs `slog.Default()`. `AnalysisRead`/`AnalysisParse` errors now carry `path` in their context map for downstream filter aggregation
- `.github/dependabot.yml` — weekly Go module dependency PRs (Lars's mono-repos allow major bumps for downstream review)
- `.erraudit.yaml` — documents the recommended `erraudit --quiet .` invocation for CI / local runs

- DOT coupling graph changed from directed (`digraph`) to undirected (`graph`) — temporal coupling is symmetric
- **Breaking:** `complexity.Analyze` now returns `(FileComplexity, error)` instead of `FileComplexity` — parse and read errors are no longer silently swallowed (`31d6acb`)
- **Breaking:** `run()` in `main.go` now accepts `errOut io.Writer` as its third parameter for stderr warnings during analysis (`31d6acb`)
- **Breaking:** `run()` and `resolveSince` now accept `context.Context` as the first parameter — propagates cancellation/timeout through `git.Collect` and `git.ResolveTag` instead of internal `context.Background()` fallback
- **Breaking:** `report.Render` now takes `funcs []hotspot.FunctionResult` — JSON output embeds a `"functions"` array inline instead of producing a second document on stdout (fix for `--format json --functions N` regression)
- `run()` refactored — extracted `analyzeFiles`, `filterResults`, `renderReport`, `checkThreshold` sub-functions for lower cognitive complexity (`d50dea0`)
- `--version` now works before flag parsing via `hasVersionFlag()` — succeeds even with invalid flags (`7b42638`)
- `parseFailRisk` thresholds extracted as named constants (`failRiskCritical`, `failRiskHigh`, `failRiskMedium`, `failRiskLow`) with documented rationale (absolute scores, NOT derived from `RiskBand` percentages)
- `report.Render` format dispatch refactored into 4 helper functions (`renderTableReport`, `renderMarkdownReport`, `renderCSVReport`, `renderJSONReport`), reducing cyclomatic complexity from 17 to ~5 (`31d6acb`)
- `main.go` error handling simplified — single `errors.HandleError()` call replaces manual `errors.Is` + hardcoded exit codes (`31d6acb`)
- Removed bespoke `internal/fault` package (never released) — superseded by `internal/errors` (`31d6acb`)
- Codebase reformatted to comply with the new lint profile (`f30cb15`)
- `.golangci.yml` tuned per Pareto plan: 18 stylistic linters explicitly disabled (varnamelen, paralleltest, wrapcheck, mnd, cyclop, exhaustive, tagliatelle, err113, goconst, gochecknoglobals, lll, noctx, forbidigo, prealloc, predeclared, wsl_v5, testpackage, perfsprint, nonamedreturns, makezero, gosec) with per-linter rationale in comments. Down from ~248 to 0 lint issues.

### Dependencies

- Added `github.com/larsartmann/go-error-family v0.10.0` — Lars's zero-dependency typed error library providing Family classification, BSD exit codes, and message template registry (`31d6acb`). The only non-stdlib dependency.

### Infrastructure

- CI `govulncheck` job in `.github/workflows/ci.yml` (`4e22f8a`)

### Fixed

- `classifyGitError` now matches `"does not have any commits yet"` for empty repos instead of falling through to generic `git.collect_failed` (`d50dea0`)
- SLOC counting no longer includes brace-only lines (`{`, `}`, `(`, `)`, `;`, `,`) — matches competitor behavior (`34da36d`)
- `ctx.Err()` and `sc.Err()` in `parseNumStat` now properly wrapped as Infrastructure errors instead of bare returns (`d50dea0`)
- `--version` output failure no longer rendered as "check output path" — dedicated `CLIOutput` error code fixes the semantic lie (`d50dea0`)
- All 5 erraudit violations resolved: 2 real code fixes (ignored file close, context loss on version output), 3 documented `//nolint:erraudit` suppressions for false positives (`bade91c`)
- **`--format json --functions N` regression:** the two renderers used to emit two JSON documents on stdout, breaking `jq`. Now embedded inline under `"functions"` array.
- `--functions 0` now correctly omits function data from every output format (table, markdown, CSV, JSON) — previously the JSON key always appeared because `RankFunctions` always returned at least one entry for non-empty Go repos.

## [0.1.0] - 2026-08-10

Initial release — code complexity × churn hotspot analysis for Go repositories using the Tornhill methodology.

### Added

- Core hotspot analysis: complexity x recency-weighted churn scoring using the Tornhill methodology (`d2c7507`)
- Git churn collection via `git log --numstat`: commits, lines added/deleted, recency-weighted churn, author sets, first/last touch timestamps, co-change data for coupling (`d2c7507`)
- Go cyclomatic complexity via `go/ast` (zero CGo) — true McCabe complexity with per-function breakdown (`d2c7507`)
- Indentation-based complexity for non-Go files (CodeScene approach) (`d2c7507`)
- Temporal coupling analysis using the code-maat formula: `degree = sharedCommits / ceil(avg(totalCommits)) x 100` (`d2c7507`)
- Four output formats: table, markdown, CSV, JSON (`d2c7507`)
- File filtering: extension filter, test file toggle, generated file detection (suffix-based), path prefix filter, vendor exclusion (`d2c7507`)
- Six sort modes via `--sort` flag: hotspot, stable, churn, commits, complexity, age (`d40de29`)
- Configurable metrics: `--complexity` (cyclomatic/indentation/sloc) and `--churn` (weighted/commits/lines) (`d2c7507`)
- Risk banding relative to max hotspot score: critical, high, medium, low (`d2c7507`)
- Author names surfaced in all output formats (table, markdown, CSV `author_names` column, JSON `author_names` field) (`6999d76`)
- Content-based generated file detection via `// Code generated ... DO NOT EDIT` header scan (`6999d76`)
- `--fail-above float64` flag for CI gates: exits with code 2 when the max hotspot exceeds a threshold (`6999d76`)
- `--output string` flag to write reports to a file instead of stdout (`6999d76`)
- `--min-commits int` flag to filter low-churn files from results (`6999d76`)
- `--author string` flag to filter results to files touched by a given author (case-insensitive) (`6999d76`)
- `examples/` directory with basic and coupling library-usage examples (`6999d76`)

### Changed

- **Breaking:** `report.Render` now returns `error` — all renderers propagate write errors via `strings.Builder` + single `io.WriteString` with error check (`6bc7a28`)
- Reporter refactored: all `fmt.Fprintln`/`Fprintf` calls replaced with batched `strings.Builder` output (`6bc7a28`, `3f4254f`)
- **Breaking:** `git.Collect` now takes `context.Context` as its first parameter and uses `exec.CommandContext` for cancellation support (`6999d76`)
- `run()` in main.go now accepts `io.Writer` instead of `*os.File` to support the `--output` flag (`6999d76`)

### Fixed

- Error handling in `collector.go`: blank-identifier error discards replaced with explicit error checks and stderr context (`6bc7a28`)
- Spelling: `unparseable` → `unparsable` in collector.go comment (`6bc7a28`)
- Removed redundant custom `max()` function — Go 1.21+ builtin used instead (`6bc7a28`)
- Applied `strings.Cut` simplifications in `normalizeRename` (`6bc7a28`)
- `AgeDays()` now returns `math.MaxInt32` for zero-time instead of 0, resolving the contradiction where the method reported "fresh" while the sort treated zero-time as oldest (`6999d76`)

### Infrastructure

- `.golangci.yml` lint config (errcheck, gosec, govet, ineffassign, misspell, revive, staticcheck, unused) (`6999d76`)
- `flake.nix` with build/test/lint/format/vet apps and devShell (`6999d76`)
- `.github/workflows/ci.yml` — build, test (race), vet, lint on push and PR (`6999d76`)
- Benchmark tests for collect, analyze, score, and render (`6999d76`)
- Fuzz tests for `splitNumStat` and `normalizeRename` (`6999d76`)
- Golden-file tests for all four output formats with `-update-golden` flag (`6999d76`)
- Error-path tests for `report.Render` via `failingWriter` (`6999d76`)

[Unreleased]: https://github.com/LarsArtmann/go-hotspot/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/LarsArtmann/go-hotspot/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/LarsArtmann/go-hotspot/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/LarsArtmann/go-hotspot/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/LarsArtmann/go-hotspot/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/LarsArtmann/go-hotspot/releases/tag/v0.1.0
