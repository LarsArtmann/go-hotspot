# Status Report — Fundamental Architecture/Math Mistake Hunt (Fix Phase)

**Type:** point-in-time status of the fix phase that followed
`2026-12-03_20-38_fundamental-math-architecture-mistake-hunt-status.md`.
**Author:** Crush (glm-5.4), 2026-12-04 01:03 CET.
**Head at report time:** `707d8f0` (auto-commit daemon). Working tree clean.

## Scope line

Describes this session's run only (20:38 → 01:03). Supersedes the "NOT
STARTED" section of the first report.

VERIFIED in this session:

- All code fixes below are in HEAD. Last full green run on that code state:
  `GOEXPERIMENT=jsonv2 go test ./...` (all 7 packages ok),
  `go test ./... -race -gcflags=all=-l` ok, `go vet ./...` clean,
  `golangci-lint run --timeout 5m ./...` → "0 issues". After that run only
  `flake.nix` changed (version string 0.3.0 → 0.5.0).
- CI lint failure reproduced locally (2 findings in `templ.go`) and fixed.
- Fleet measurement on the first 250 repos with overview's invocation
  (`--ext auto --since "1 year" --exclude-message ...`), 160 repos with ≥ 20
  files: max score min 0.155, p10 0.243, median 0.632, max 1.000. By max
  score: 75 repos ≥ 0.66, 59 ≥ 0.33, 26 ≥ 0.10, none below. Per file: 312
  critical, 484 high, 1965 medium, 37925 low (relative bands).
- Language scale on CV: Go 13.9, TypeScript 8.2, JavaScript 27.0 cyclomatic
  per 100 SLOC (before: Go 15, TS 86, JS 125). Top-10 of CV now 7 Go files.
- New regression tests pass: run from a subdirectory, rename chain a→b→c
  keeps 4 commits on the final path, non-ASCII file name, `--min-commits`
  applied to score and coupling, empty window errors, JSON carries `risk`.

NOT verified (named gaps):

- **No documentation was changed.** The two doc subagents were still running
  at 01:03 with zero writes. README, DESIGN, AGENTS, DOMAIN_LANGUAGE,
  CHANGELOG, FEATURES, TODO_LIST still describe the old formulas, the trend
  factor, the old `--fail-risk` values and the `ceil` coupling formula.
- **Tornhill's published formula is still unconfirmed.** The research
  subagent made 97 tool calls over 2h23m without a result and was stopped.
  The product form was kept on branding grounds ("complexity × churn"), not
  on a verified source. If Tornhill uses the mean of two normalized values,
  the combination form is a design decision to revisit.
- `nix build`, `nix flake check`, dprint, and the DOMAIN_LANGUAGE citations
  gate were not run. GitHub CI not re-run.
- `LC_ALL=C`, `%aN` mailmap names, and unquoting of still-quoted paths have
  no dedicated test (only the non-ASCII end-to-end test).
- Overview (the downstream consumer) was not changed. With the new scale its
  absolute bands (0.15/0.08/0.03 on `MaxScore`) will flip from "every project
  low" to "most projects critical". This is a known, unfixed consumer break.
- The per-function share and bodyless-func fixes have unit tests but no
  end-to-end run on a real repository with assembly stubs.

## a) FULLY DONE

| #  | Item                                                                                                                                     | Evidence                                                                                    |
| -- | ---------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| 1  | Score scale: max-normalization, maxima only over files with both complexity and churn                                                    | `score.go` `Score`; tests `TestScoreMaxNormalized`, `TestScoreZeroChurnFileDoesNotSetScale` |
| 2  | Trend factor removed from score and `RiskBand`; "stable" band gone; JSON `trend_factor` kept as constant 1                               | `TestScoreIgnoresBurstPattern`, golden `json.txt`                                           |
| 3  | `--fail-risk` recalibrated to 0.66 / 0.33 / 0.10 / 0.03                                                                                  | `main.go` constants, `TestParseFailRisk`, fleet table above                                 |
| 4  | Coupling: true mean (no `ceil`), revisions = commits ≤ 30 files, `MinRevs` option, `--coupling-min-revs` flag, pairs stored once         | `coupling.go`, `collector.go` `flushCoupling`, 5 new tests                                  |
| 5  | `RankFunctions` shares by decision points, sums to the file score                                                                        | `TestRankFunctionsSharesSumToFileHotspot`                                                   |
| 6  | Complexity: nil `fn.Body` guard, `select default` not counted, language-aware comments, keyword-based non-Go estimate, templ.go lint fix | `internal/complexity` (subagent), package tests + lint clean                                |
| 7  | Collector: repo root via `git rev-parse --show-toplevel`, rename chains, `core.quotePath=false` + unquote, `%aN`, `LC_ALL=C`             | `cmd/go-hotspot/regression_test.go`                                                         |
| 8  | Pipeline: `--min-commits`/`--author` pruned before scoring and coupling; empty window returns `GitNoCommits`                             | `pruneHistory`, `TestListFiltersApplyToScoresAndCoupling`, `TestEmptyWindowIsNoCommits`     |
| 9  | `risk` field added to JSON and CSV; contract test and goldens updated                                                                    | `contract_test.go`, `testdata/golden`                                                       |
| 10 | Concentration insight fixed to the ten most churned files; "no absolute thresholds" comment corrected                                    | `insights.go`                                                                               |
| 11 | `scripts/measure-fleet.sh` committed; `examples/basic` compiles again; flake version 0.5.0                                               | `scripts/`, `flake.nix`                                                                     |

## b) PARTIALLY DONE

| # | Item                                                                  | What is missing                                                                                                                                 |
| - | --------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| 1 | Docs update (README, DESIGN)                                          | subagent running, nothing written                                                                                                               |
| 2 | Docs update (AGENTS, DOMAIN_LANGUAGE, CHANGELOG, FEATURES, TODO_LIST) | subagent running, nothing written                                                                                                               |
| 3 | Research                                                              | code-maat verified earlier; Tornhill formula not                                                                                                |
| 4 | Measurement tooling                                                   | `measure-fleet.sh` is in the repo; the distribution and language-share helpers (`dist.sh`, `lang.py`) live in `/tmp/hs-review` and will be lost |
| 5 | Consumer contract                                                     | `risk` is emitted; overview still uses its own thresholds                                                                                       |

## c) NOT STARTED

1. Update overview's banding (`~/projects/overview/internal/server/hotspot_types.go`).
2. CHANGELOG 0.5.0 entry, git tag, release.
3. `nix build` / `nix flake check` after the version bump; dprint; citations gate.
4. Tests for `LC_ALL=C`, `%aN`, quoted-path unquoting, mega-commit revision counting end-to-end.
5. Bundle heuristic in `isGenerated` (vendored `*.js` with 22k estimated cyclomatic).
6. Replace `analyzeFiles` mutation with an explicit filtered history.
7. Binary-file numstat rows: decide and document.
8. Brutal-self-review HTML report under `docs/reviews/` (the first report deferred it too).
9. Annotate the first status report's open items as done.
10. Reorder `git log` history: all fixes landed as "chore: auto-commit N changed file(s)" chunks, including intermediate broken states.

## d) TOTALLY FUCKED UP!

- **Documentation is now lying more than before.** The code changed on every
  formula; the docs were not touched for 4.5 hours. Until the doc pass lands,
  README, DESIGN and DOMAIN_LANGUAGE describe a tool that no longer exists.
- **Overview will show the opposite wrong picture.** Before: every project
  `low`. After: by the fleet table, 134 of 160 projects would be `high` or
  `critical` under overview's copied thresholds. A consumer break I knew
  about and did not fix.
- **Trend-factor removal and the 0.66/0.33/0.10 thresholds were decided by
  me**, against the three questions the first report put to the user. The
  user said "get this all done", so I decided; the decisions are reversible
  but not confirmed.
- **Product form kept without a source.** go-cqrs-lite shows the product's
  weak spot: when the complexity leader and the churn leader differ, no file
  approaches 1.0 (0.002 before the zero-churn guard; the guard fixed that
  case, not the property).
- **Relative RISK vs absolute `--fail-risk` share the same numbers** (66/33/
  10) by my choice, which invites the confusion AGENTS.md warns about. The
  top file of every run is `critical` by construction.
- **Session hygiene:** the measurement helpers are in `/tmp` again (the first
  report listed this as a lesson); `golangci-lint fmt` and a `git stash/pop`
  by the complexity subagent ran against a tree with my in-progress edits
  (no loss, but risky); the Go build cache wedged once (`go clean -cache`).
- **Efficiency:** three broken regex passes over test files, three broken
  iterations of the awk in the measurement script (header row, wrong column
  twice), a false alarm (hermes-agent "max 139994" was my awk splitting a
  quoted author list), a wrong field name given to the subagent (`n.Comm`),
  a wrong expected value in the same prompt (`select default` → 3, not 2),
  and one dispatch rejected for a model id (`zai/glm-5.3-flash` vs
  `glm-5.3-flash`).

## e) WHAT WE SHOULD IMPROVE!

1. Land the doc pass, then make the formula-bearing docs tested or generated
   from the code (a doc test that renders README's flag table from the flag
   definitions).
2. Fix overview in the same change: band by the emitted `risk`, or by the
   new thresholds; then raise `schema_version` to 2 and drop `trend_factor`.
3. Decide the combination form with evidence: run the fleet with product vs
   mean-of-normalized and compare which top files each surfaces. Record the
   decision in DESIGN.md with or without Tornhill's formula.
4. Separate the two scales in the output: keep RISK relative, but give the
   absolute gate its own vocabulary (e.g. `--fail-above` only, documented
   percent-of-leader semantics).
5. Commit the distribution and language-share helpers next to
   `measure-fleet.sh` so the before/after is reproducible.
6. Give subagents tests-first and exact facts; my two wrong prompt facts cost
   a round trip each.
7. Commit work with real messages before the daemon does; the history of this
   change is currently unreadable.

## f) Up to 50 things we should get done next (impact order)

**P0 — truth and the consumer**

1. Finish README + DESIGN update (running).
2. Finish AGENTS, DOMAIN_LANGUAGE, CHANGELOG, FEATURES, TODO_LIST (running).
3. Update overview banding to the new scale or `risk`.
4. Re-run `golangci-lint`, `go test`, race, dprint, citations gate on the final tree.
5. Push and confirm GitHub CI green (lint was red before).
6. Tag v0.5.0 once docs and CI are green.

**P1 — decisions and evidence**

7. Decide product vs mean of normalized values with a fleet comparison.
8. Confirm Tornhill's formula and churn guidance from a primary source (book or his blog), or record it as unconfirmed in DESIGN.
9. Rename or re-document `--fail-risk` vs RISK.
10. Document the zero-churn rule (pure renames score 0 and do not set the scale).
11. Add `--churn commits` guidance: lines-based churn counts a file's creation as churn.
12. Add bundle/vendor heuristic to `isGenerated` (minified single-line `*.js`).

**P1 — tests**

13. Test `LC_ALL=C` under a non-English locale.
14. Test `%aN` with a `.mailmap`.
15. Test unquoting of a path containing a quote character.
16. End-to-end test: mega-commit excluded from `CouplingRevs` and from pairs.
17. End-to-end test for `--coupling-min-revs`.
18. Test bodyless FuncDecl through the CLI on a repo with a `.s` file.
19. Property test: function shares sum to file score for random inputs.
20. Property test: score is invariant when files that are not new maxima are added.
21. Test CSV `risk` column in the golden contract.
22. Mixed-language regression test (TS file vs equivalent Go file) exists in the package; add one at CLI level with `--ext auto`.

**P2 — cleanup**

23. Commit `dist`/language-share helpers under `scripts/`.
24. Replace `analyzeFiles` mutation with an explicit filtered history.
25. Decide on binary-file numstat rows.
26. Consider `%aE` for author identity.
27. Raise `schema_version` to 2 and drop `trend_factor` once overview is updated.
28. Remove `normalizeRename` if only tests use it, or keep it as the documented helper.
29. `hasAuthor` is whole-name `EqualFold`; decide on substring or email matching.
30. Review `SortStable` naming (it sorts ascending by hotspot, unrelated to the old "stable" band).
31. Review `--include-tests=true` default against the methodology.
32. `analyzeFiles` reports "no longer exist on disk" before pruning; report after.
33. Make `flushCoupling`'s `maxCouplingFiles` a flag (code-maat `--max-changeset-size`).
34. Temporal-coupling time windows (`--temporal-period`).
35. Knowledge islands / real bus factor.
36. `--functions` for non-Go languages.
37. Snapshot/baseline CI mode instead of absolute thresholds.
38. Public library API (ROADMAP).
39. Brutal-self-review HTML report under `docs/reviews/`.
40. Annotate the first status report (items done in this session).
41. docs-health VERIFY over the corpus after the doc pass.
42. Re-run docs-health HARVEST of this section into `TODO_LIST.md` / `ROADMAP.md`.
43. Delete the stale root binary `go-hotspot` and the `result` symlink if untracked (check `.gitignore`).
44. Re-measure the fleet with the mean form for item 7 and record both tables.
45. Check other consumers of `--format json` besides overview (only a filename grep was done).
46. Add the fleet before/after tables to CHANGELOG 0.5.0.
47. Pin `golangci-lint` version in CI (`@latest` let the lint job break without a code change).
48. Add a `scripts/verify.sh` that runs build, vet, test, race, lint, dprint in one call.
49. Keep `AGENTS.md` Go version and git flags in sync automatically or drop them from AGENTS.md.
50. Stop using `/tmp` for anything meant to survive the session.

## g) Questions I can NOT figure out myself

1. **Combination form.** Keep the product `(cx/maxCx) × (ch/maxCh)` (brand:
   "complexity × churn", requires both dimensions, can leave no file near 1.0
   when the two leaders differ) or switch to the mean of the two normalized
   values (always ≥ 0.5 for the leader of either dimension)? I cannot settle
   this without Tornhill's source, which I failed to fetch.
2. **overview.** Should I change the overview repo in the same pass (band by
   the emitted `risk`, bump go-hotspot's `schema_version` to 2, drop
   `trend_factor`), or leave overview on its copied thresholds and only file
   the follow-up? Until then its fleet heatmap reads `high`/`critical` for
   most projects.
3. **Commit and release.** The auto-commit daemon has already committed all
   code as "chore: auto-commit" chunks. Do you want a v0.5.0 tag and release
   once docs and CI are green, and should I rewrite nothing (leave the
   daemon's history as is)?

---

## Follow-up, same session (after the doc subagents)

- **Docs done.** README, DESIGN, AGENTS, DOMAIN_LANGUAGE, CHANGELOG (0.5.0 block), FEATURES and TODO_LIST describe the new formula, thresholds (0.66 / 0.33 / 0.10 / 0.03), `--coupling-min-revs`, the keyword estimate and the removed trend factor. Every backticked citation in DOMAIN_LANGUAGE resolves to a Go symbol.
- **Coupling formula confirmed at source.** `adamtornhill/code-maat` `logical_coupling.clj` computes `coupling = as-percentage(shared / average(revs))` with the true mean and applies `math/ceil` only to the displayed `average-revs`; `coupling_algos.clj` drops revisions above the max change-set size, like our mega-commit guard. One deviation found and fixed: code-maat gates on the pair's **average** revisions (`within-threshold?`), the code checked each side. `Coupling` now uses the average (test `TestCouplingMinRevsAppliesToPairAverage`, `internal/hotspot/score_test.go`).
- **Still open:** Tornhill's own hotspot formula (question 1) was not fetched; the product form stands as my decision, not as a verified match.
- **Helpers moved:** `scripts/summarize-fleet.sh`, `scripts/language-scale.py` replace the temporary files in `/tmp/hs-review/`.
- **Not re-run:** GitHub CI (branch unpushed), the v0.5.0 tag.

---

_Waiting for instructions on the three questions above. Nothing is in flight._
