# Status Report — Fundamental Architecture/Math Mistake Hunt (Read + Research Phase)

> **Annotated 2026-12-04:** findings #1 to #12 below are fixed in code and documented; see `2026-12-04_01-03_math-architecture-fix-phase-status.md` (and its follow-up section) for what landed and which three questions are still open.

**Type:** point-in-time status of the session "find fundamental Software
Architecture/Math mistakes" in go-hotspot.
**Author:** Crush (glm-5.4), 2026-12-03 20:38 CET.
**Phase reached:** READ + RESEARCH + partial VERIFY. **No source file was
changed. Nothing is fixed yet.**

## Scope line — what this report verified and what it did not

Describes commit `d647f65` (`fix: refresh vendorHash so the flake package
builds again`), working tree clean at report time.

VERIFIED in this session:

- Every non-test source file read in full: `cmd/go-hotspot/main.go`,
  `internal/git/collector.go`, `internal/complexity/counter.go`,
  `internal/complexity/templ.go`, `internal/hotspot/score.go`,
  `internal/hotspot/coupling.go`, `internal/hotspot/insights.go`,
  `internal/report/reporter.go`, `internal/report/graph.go`,
  `internal/errors/{errors,templates}.go`; plus `README.md`, `DESIGN.md`,
  `AGENTS.md`, `docs/DOMAIN_LANGUAGE.md`, `flake.nix`, `examples/*`.
- Baseline is green locally: `GOEXPERIMENT=jsonv2 go build ./...`,
  `go vet ./...`, `go test ./...` (all 7 packages ok).
- code-maat source read from GitHub (`src/code_maat/analysis/
  {logical_coupling,coupling_algos,math,churn}.clj`, `cmd_line.clj`).
- Downstream consumer read: `~/projects/overview/internal/server/
  {hotspot_types,hotspot_source,hotspot_view}.go`.
- Empirical measurement over the first 70 fleet repos with a binary built
  from HEAD, using overview's exact invocation (`--format json --ext auto
  --top 0 --since "1 year" --exclude-message ...`), plus per-language
  complexity statistics on 6 mixed-language repos. Numbers quoted below are
  from that run.
- Reproduced locally: running from a repository subdirectory returns an
  empty report.

NOT verified (named gaps):

- **Tornhill's published hotspot formula** (average vs product, max- vs
  sum-normalization) and his churn-metric recommendation. The web fetch hit
  a provider rate limit; Tornhill's `maat-scripts` default branch holds no
  hotspot script and the branch lookup failed. My recollection (2nd ed. /
  "Software Design X-Rays": `hotspot = (complexity/max + churn/max) / 2`,
  churn = revisions) is therefore **unconfirmed** and must not be cited as
  fact until fetched.
- **CI is red on GitHub** (3 of the last 5 runs, latest run `45765369925`,
  2026-11-26). Not inspected. Local build/test/vet pass, so the failure is
  probably lint, vulncheck, or the `hotspot` CI job — unknown.
- Suspected defects marked "UNVERIFIED" below were reasoned from source only:
  asm-stub crash, rename-chain history loss, quoted non-ASCII paths, trend
  factor under `--until`, function-level share inflation.
- Test files (`*_test.go`, ~4,400 lines) were not read; which behaviors they
  pin is unknown.
- `FEATURES.md`, `TODO_LIST.md`, `ROADMAP.md`, `CHANGELOG.md` were not read
  (only grepped for "trend": no hit outside ROADMAP's unrelated items).
- **Measurement artifacts lost:** `/tmp/hs-review` (baseline binary, scripts,
  `baseline-scale.txt`) no longer exists. The table survives only in the
  session transcript and must be regenerated before/after any fix.
- `golangci-lint` not run this session.

---

## a) FULLY DONE

| # | Item                                                                                                              | Evidence                                                     |
| - | ----------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| 1 | Workspace preflight (tree, git status, README, AGENTS, examples, go.mod)                                          | two bash rounds                                              |
| 2 | Full read of all non-test source and the three design docs                                                        | see scope line                                               |
| 3 | Baseline build/vet/test confirmed green locally                                                                   | `go test ./...` all ok                                       |
| 4 | code-maat coupling algorithm read at source; go-hotspot's deviations identified (see d/#3)                        | `logical_coupling.clj`, `coupling_algos.clj`, `cmd_line.clj` |
| 5 | Downstream JSON contract understood (schema_version pinned to 1, absolute band thresholds duplicated in overview) | `overview/internal/server/hotspot_{types,source}.go`         |
| 6 | Fleet measurement of raw score scale (70 repos) and language scale mismatch (6 repos)                             | section d/#1, d/#4                                           |
| 7 | Subdirectory bug reproduced                                                                                       | section d/#6                                                 |

## b) PARTIALLY DONE

| # | Item                          | What is missing                                                                                  |
| - | ----------------------------- | ------------------------------------------------------------------------------------------------ |
| 1 | RESEARCH: methodology         | code-maat done; Tornhill formula + churn guidance unconfirmed (rate limit, branch lookup failed) |
| 2 | VERIFY: reproduce each defect | 1 of 7 reproduced empirically (subdir); the other 6 are source-reasoned only                     |
| 3 | Fix plan                      | draft list exists in the session todo list; not reflected against tests, not decided             |
| 4 | Consumer impact analysis      | overview read; no other consumers checked beyond a filename grep (only docs hit)                 |

## c) NOT STARTED

Every fix. In detail:

1. Fix score scale (normalization) so `--fail-above`, `--fail-risk`, CSV, JSON are meaningful.
2. Decide and implement trend-factor fix (remove vs repair).
3. Fix coupling degree (spurious `ceil`, revision counts, `min-revs` conflation).
4. Fix Go-vs-non-Go complexity scale mismatch.
5. Fix `RankFunctions` share math.
6. Fix collector: asm-stub nil deref, subdirectory run, rename chains, quoted paths.
7. Fix pipeline ordering (`--min-commits`/`--author` applied after scoring and coupling).
8. Re-measure fleet before/after.
9. Docs: AGENTS.md, DOMAIN_LANGUAGE, README, DESIGN, FEATURES, CHANGELOG, TODO_LIST, ROADMAP.
10. Lint run (`golangci-lint run ./...`), race tests.
11. CI failure triage (run `45765369925`).
12. docs-health HARVEST of section (f) into `TODO_LIST.md` / `ROADMAP.md`.
13. Brutal-self-review HTML report (`docs/reviews/...`) demanded by the originally loaded skill; superseded for now by this status report.
14. `--ext auto` / `isCommentLine` review (`*`, `--`, `#` prefix misclassification).

## d) TOTALLY FUCKED UP! (findings, by severity)

### #1 The hotspot score has no usable absolute scale — CRITICAL, measured

`hotspot.Score` divides each dimension by the project-wide **sum** and
multiplies (`internal/hotspot/score.go:294-300`). The raw score therefore
scales with roughly `1/N²` (N = files analyzed).

Measured, 70 fleet repos, overview's invocation:

| Repo                | Files | Max raw hotspot | Rows that print `0.000000` in CSV |
| ------------------- | ----- | --------------- | --------------------------------- |
| BuildFlow           | 1224  | 1.56e-05        | 1050 (86%)                        |
| CV                  | 1103  | 4.08e-04        | 923 (84%)                         |
| DiscordSync         | 962   | 4.66e-04        | 847 (88%)                         |
| cqrs-htmx           | 735   | 1.50e-04        | 555 (76%)                         |
| ast-state-analyzer  | 662   | 9.72e-05        | 390                               |
| art-dupl            | 436   | 1.56e-04        | 269 (62%)                         |
| ai-task-prioritizer | 295   | 8.17e-03        | 171                               |
| ActaFlow            | 279   | 1.48e-04        | 189                               |
| cmdguard            | 70    | 1.04e-03        | 32                                |
| book-me             | 14    | 5.43e-02        | 0                                 |
| ai-nix-benchmark    | 16    | 2.00e-02        | 2                                 |
| clipboard-monitor   | 5     | 6.80e-02        | 0                                 |
| company-master-data | 1     | 3.64e-01        | 0                                 |

Consequences, all confirmed by the numbers:

- `--fail-risk` thresholds (`cmd/go-hotspot/main.go:654-659`):
  `critical=0.15`, `high=0.08`, `medium=0.03`, `low=0.01`. No real project
  reaches `critical` or `high`; `medium` is reached only by a 16-file repo;
  `low` only by repos with ≤ 14 files. The comment "the same threshold works
  across projects of any size" and the README row
  (`--fail-risk ... the RISK column is relative; these are not`) are false.
  The CI gate is a no-op for every real repository.
- overview (`hotspot_types.go:28-33`) copies the same thresholds and bands
  each project by `MaxScore` → every real project is `low`; the fleet risk
  heatmap cannot discriminate.
- CSV writes the score with 6 fixed decimals (`reporter.go:361`,
  `:573`) → for most large repos the majority of rows carry an
  indistinguishable zero.
- JSON `hotspot` is not comparable across runs or repos: adding files, or
  any of `--ext`/`--paths`/`--include-tests`, rescales every score.

### #2 The churn trend factor — CRITICAL (source-reasoned, UNVERIFIED)

`internal/hotspot/score.go:229-254` and `:315-350`, introduced in commit
`519b10c`:

- **Double-counts recency.** The default churn metric is already
  recency-decayed (`Weighted`, half-life 180 d). The trend factor
  `1/(1 + age/span)` is a second decay clock with no flag and no relation to
  `--recency`.
- **Window-censored span.** `FirstTouch` is the first touch _inside the
  window_. With `--since 30.days` every span is ≤ 30 − age, so any file not
  touched in the last ~21 days is capped to `low` regardless of score.
- **Wall-clock reference.** It uses `now`, not the window end. With
  `--until "1 year ago"` every file's factor is ≤ 0.5 → nothing can be
  `high`/`critical`. Scores also drift daily with zero commits, so
  `--fail-risk` results are not reproducible.
- **Applied twice.** Multiplied into `Hotspot` and then re-applied as caps
  inside `RiskBand`.
- **Inverts a core signal.** A single-day burst is `stable` after 5.7 days;
  a complex new file written over 4 days and merged 16 days ago gets 0.20 →
  `low`. New, burst-written complex code is demoted, which is the opposite of
  the "recently rewritten code is the risk" premise.
- **Undocumented.** README, DESIGN.md, DOMAIN_LANGUAGE.md, FEATURES.md all
  state `hotspot = normalized(complexity) × normalized(churn)` with no trend
  term. Only the JSON field `trend_factor` and AGENTS.md hints exist.
- **Root cause it patched:** lines-based churn counts a one-off 3,000-line
  creation as 3,000 "churn". The patch hides the symptom; the cause
  (lines-as-churn for single-commit files) remains.

### #3 Temporal coupling deviates from code-maat — HIGH (verified at source)

README, DESIGN.md, DOMAIN_LANGUAGE.md and `coupling.go:35-39` claim the
"code-maat formula" `degree = shared / ceil(avg(revs)) × 100`.

- code-maat (`logical_coupling.clj`) computes the degree with the **true
  mean**; `math/ceil` is applied only to the displayed `average-revs`
  column. go-hotspot's `math.Ceil(avgRevs)` (`coupling.go:72`) is a
  misreading. Example: revs 3 and 4, shared 3 → code-maat 85.7 %,
  go-hotspot 75 %. Pairs are dropped at the 30 % boundary.
- code-maat removes oversized change sets **before** counting module
  revisions, so numerator and denominator come from the same revision set.
  go-hotspot keeps mega-commit revisions in `Commits` (denominator) while
  they can never be shared (numerator) → systematic downward bias.
- go-hotspot uses `MinSharedCommits` for code-maat's separate `--min-revs`
  (minimum average revisions). Same default (5), different meaning.
- `CommitsWith` stores every pair in both directions (A→B and B→A) and the
  `Coupling` loop then deduplicates: 2× memory, avoidable.

### #4 Go and non-Go "cyclomatic" are incommensurable — HIGH (measured)

Go gets true McCabe via `go/ast`; every other language gets
`Indentation/4 + 1` (`counter.go:77`). Measured with `--ext auto`:

| Repo                | Language   | Files | Share of SLOC | Share of complexity mass | Median CYC / 100 SLOC |
| ------------------- | ---------- | ----- | ------------- | ------------------------ | --------------------- |
| CV                  | Go         | 1000  | 87.6 %        | 53.0 %                   | 15                    |
| CV                  | TypeScript | 49    | 6.1 %         | 26.5 %                   | 86                    |
| CV                  | JavaScript | 16    | 2.7 %         | 19.1 %                   | 125                   |
| cqrs-htmx           | Go         | 706   | 91.4 %        | 68.8 %                   | 16                    |
| cqrs-htmx           | JavaScript | 6     | 2.9 %         | 18.3 %                   | 118                   |
| ai-task-prioritizer | Go         | 281   | 95.2 %        | 74.8 %                   | 14                    |
| ai-task-prioritizer | JavaScript | 7     | 2.9 %         | 23.9 %                   | 121                   |

JS/TS files carry 6–8× the complexity weight per line and ~19× per file
(median 188 vs 10). In mixed repos the top-10 is routinely 10/10 non-Go
(1ATemplate, accounting-pitch-deck, ai-nix-benchmark,
anime-comic-pipeline, ArtCode, artmann-holding, artmann-holding-website).
The estimate is also style-dependent (2-space vs 4-space vs tabs). Since
overview runs `--ext auto`, the fleet heatmap is biased against every
non-pure-Go project.

### #5 Function-level shares do not sum to 1 — MEDIUM (source-reasoned, UNVERIFIED)

`RankFunctions` (`score.go:420`) uses `file_hotspot × func_cyc / file_cyc`
while file cyclomatic is `1 + Σ(func_cyc − 1)`. A file with 10 branch-free
functions has `file_cyc = 1`; each function receives 100 % of the file's
hotspot. DOMAIN_LANGUAGE.md documents the wrong formula as intended.

### #6 Running from a subdirectory returns an empty report — MEDIUM (reproduced)

From `internal/hotspot`: `go-hotspot --format json .` → `total_files: 0`,
stderr "25 file(s) in git history no longer exist on disk — skipped", exit 0.
Cause: git prints root-relative paths, `complexity.Analyze` opens them
against the cwd. The message blames the repository for a path bug.

### #7 Likely crash on assembly-implemented functions — MEDIUM (UNVERIFIED)

`analyzeGo` (`counter.go:180-181`) dereferences `fn.Body` for every
`FuncDecl`; `cyclomaticOfFunc` explicitly handles a nil body. A bodyless
declaration (`func Syscall(...)` with a `.s` file) should panic the tool.

### #8 Rename chains lose history; non-ASCII paths silently dropped — MEDIUM (UNVERIFIED)

`-M` plus `normalizeRename` maps `old => new` to the name _at that commit_;
after `a → b → c`, commits before the first rename are attributed to `a`
and `b`, neither of which exists on disk → dropped. Quoted paths
(`core.quotePath`, e.g. `caf\303\251.go`) are never unquoted → never found
on disk.

### #9 Pipeline ordering splits the report scope — MEDIUM

`main.go:147-167`: scoring and coupling run **before** `--min-commits` and
`--author`. The coupling table can list files the hotspot table filters
out; scores are normalized over a set the user does not see.

### #10 Architecture: process cwd is the repository-root mechanism — MEDIUM

`os.Chdir` in `enterTarget`, `--output` resolution "load-bearing", relative
reads everywhere. Produces #6, prevents multi-repo use, and makes the
library examples cwd-dependent.

### #11 Split brains / lying docs — MEDIUM

- Thresholds defined in go-hotspot constants, README, and overview
  constants/comments (four places).
- Score formula stated in README, DESIGN.md, DOMAIN_LANGUAGE.md without the
  trend factor that the code applies.
- README "Library API" snippet does not compile
  (`complexities[path] = complexity.Analyze(path)` ignores the second
  return value).
- `insights.go:5-6` claims "no absolute thresholds"; `lowComplexityCap = 15`
  and the 0.5/0.3 concentration bands are absolute.
- `concentrationInsight` ranks by hotspot, sums churn, and reports a fixed
  "top 5 % (min 3)" — a share that grows with repo size; README example
  ("3 of 1543 files") does not match the code (would be 77).
- AGENTS.md says Go 1.26.5; go.mod says 1.27; toolchain here is 1.27.3.
  AGENTS.md says `git log --numstat`; code passes `--no-merges -M`.
- `templ.go:142-143`: `strings.HasPrefix` results discarded (staticcheck
  SA4017) — the `default:`/`else` branch does nothing.

### #12 Smaller defects noticed

- `select { default: }` counts +2 (`SelectStmt` + `CommClause`) while
  `switch` `default` counts 0 — inconsistent.
- `isCommentLine` treats every line starting with `*` as a comment
  (continuation lines, spreads) and `#` lines as comments (`#include`,
  `#define`) → SLOC undercount.
- `classifyGitError` matches English stderr strings; fails under a
  non-English locale (`LC_ALL=C` not set).
- Author identity is `%an` only; one person under two names is two authors.
- `analyzeFiles` mutates `history.Files` as its filtering mechanism.
- An empty window yields "(no files match the current filters)" instead of
  the existing `GitNoCommits` error.
- JSON schema comment says to bump on semantic redefinition; fixing #1 or #2
  redefines `hotspot` while overview pins `schema_version == 1`.

## e) WHAT WE SHOULD IMPROVE!

1. Make the score scale-free (max-normalization or equivalent) so the
   existing absolute thresholds and overview's bands become discriminative.
2. Remove the double decay: one recency mechanism, one flag (`--recency`).
3. Make coupling match code-maat exactly or stop calling it the code-maat
   formula.
4. Bring non-Go complexity onto the McCabe scale, or never mix languages in
   one normalization without an explicit mode.
5. Pass the repository root explicitly (git `-C`, rooted reads) instead of
   `os.Chdir` + relative paths.
6. Apply list filters before scoring and coupling.
7. Emit the risk band in the JSON so consumers stop copying thresholds.
8. Keep docs (README, DESIGN, DOMAIN_LANGUAGE, AGENTS) generated from or
   tested against the code — the drift found here is total.
9. Measurement scripts belong in the repo (e.g. `scripts/`), not `/tmp`; this
   session lost them.

## f) Up to 50 things we should get done next (impact order)

**P0 — correctness of the numbers**

1. Fix score normalization to a scale-free form; keep ranking unchanged.
2. Recalibrate `--fail-above`/`--fail-risk` constants against the fleet on
   the new scale; verify with before/after measurement.
3. Decide trend factor: remove from `Hotspot` and `RiskBand` (recommended),
   or repair (window end as reference, uncensored span, single application).
4. Fix CSV precision (significant digits, or new scale).
5. Fix coupling degree: drop `math.Ceil`.
6. Count only coupling-eligible revisions in the coupling denominator.
7. Add separate `MinRevs` option (code-maat `--min-revs`, default 5).
8. Fix non-Go complexity scale (McCabe-scaled estimate or per-language
   calibration); add a mixed-repo regression test.
9. Fix `RankFunctions` share to `decision points / Σ decision points`.
10. Guard nil `fn.Body` in `analyzeGo`; add an asm-stub test.
11. Resolve the repository root via `git rev-parse --show-toplevel` and run
    git with `-C`; add a subdirectory test.
12. Follow rename chains to the current path; add a test.
13. Handle quoted paths (`-c core.quotePath=false` or `-z`); add a test.
14. Move `--min-commits`/`--author` filtering before scoring and coupling.

**P1 — consistency and contracts**

15. Decide `schema_version` handling for the semantic change; coordinate
    with overview (same owner, other repo).
16. Add per-file `risk` band to the JSON (additive) so overview can stop
    re-deriving thresholds; file the overview follow-up.
17. Stop storing `CommitsWith` symmetrically.
18. Fix `select default`/`switch default` counting consistency.
19. Fix `isCommentLine` (`*`, `#`, `--`) misclassification.
20. Set `LC_ALL=C` on git commands; add locale test.
21. Switch author identity to mailmap-aware `%aN`/`%aE`; add test.
22. Return `GitNoCommits` for an empty analysis window.
23. Fix `templ.go` dead `HasPrefix` branch and the named-return lint
    findings.

**P2 — docs and process**

24. Rewrite README "How it works" and the flag table to the real formulas.
25. Fix README library snippet so it compiles (or delete it).
26. Update DESIGN.md, DOMAIN_LANGUAGE.md (trend, coupling, scale, rename).
27. Update AGENTS.md (Go version, git flags, new gotchas).
28. CHANGELOG entry for every behavioral change; bump version.
29. Rebuild the fleet measurement as a committed script; record
    before/after tables in the report.
30. Inspect failing CI run `45765369925` and fix.
31. Run `golangci-lint`, race tests, `nix build`.
32. Rewrite `concentrationInsight` to a size-independent statistic; fix
    README example; fix the "no absolute thresholds" comment.
33. Re-evaluate `--include-tests=true` default against the methodology.
34. Address the lines-as-churn root cause behind the trend factor (e.g.
    exclude creation from churn, or default to commits).
35. Update golden files and all pinned tests for the new scales.
36. Add property tests: score in [0,1], shares sum to 1, scale invariance
    under adding files.
37. HARVEST this section into `TODO_LIST.md` / `ROADMAP.md`.
38. Write the brutal-self-review HTML report once fixes land.
39. Delete the stale root binary `go-hotspot` (8.6 MB, Sep 15) and the
    `result` symlink if untracked/unused (check `.gitignore` first).
40. Public API decision (ROADMAP item): `internal/` blocks all library use.

**P3 — later**

41. Make `hotspot.Result` not duplicate `FileChurn` fields wholesale.
42. Replace `analyzeFiles` mutation with an explicit filtered history.
43. Consider temporal-coupling time windows (`--temporal-period`).
44. Knowledge islands / real bus factor (ROADMAP).
45. `.templ` keyword estimate vs. indentation: document the scale
    difference (9 vs 15 per 100 SLOC).
46. Binary-file commits currently drop out of commit counts; decide and
    document.
47. Non-ASCII and rename cases in `parseCommitMarker` (author names with
    `|`).
48. `--functions` for non-Go languages.
49. Snapshot/baseline mode for CI regression instead of absolute thresholds.
50. Re-run docs-health VERIFY over the whole corpus after the fixes.

## g) Questions I can NOT figure out myself

1. **Trend factor: remove or repair?** Commit `519b10c` added it on purpose
   ("a file built once and abandoned is stable, not a hotspot"). My
   recommendation is to remove it from the score and the risk bands, because
   `--recency` already provides a tunable decay and the factor demotes new
   complex files. If the intent must stay, which behavior do you want for a
   complex file written in 4 days and untouched for 16 days: `low` (today)
   or ranked by churn decay only?
2. **Schema version and overview.** Fixing the scale changes what `hotspot`
   means while overview rejects anything but `schema_version == 1`. Keep 1
   and treat it as a bug fix (overview's bands start working with no change),
   or bump to 2 and update overview in the same pass?
3. **Non-Go complexity.** Should non-Go files be (a) rescaled to an
   approximate McCabe range by a per-language factor, (b) scored only with
   `--complexity indentation|sloc` when more than one language is present,
   or (c) left as is with a warning? This changes the fleet heatmap in
   overview for every mixed-language project.

---

_Waiting for instructions. No source file was modified; this report is the
only new file._
