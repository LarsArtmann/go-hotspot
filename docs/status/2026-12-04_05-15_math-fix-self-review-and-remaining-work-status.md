# Status Report — Math/Architecture Fix: Self-Review and Remaining Work

_Generated 2026-12-04 05:15. Scope: this session only (resume after the 01:03
report through now). Reports on what was done and what I noticed, nothing
else. Supersedes the "Follow-up" section of
`2026-12-04_01-03_math-architecture-fix-phase-status.md` where they differ._

## Where we stand in one paragraph

All code and doc changes for the "fundamental math/architecture mistakes" task
are in the working tree and committed by the auto-commit daemon. Every local
gate is green: build, vet, tests, race tests, lint, dprint, `nix build`,
`nix flake check`. The branch is **34 commits ahead of origin and unpushed**,
so GitHub CI has not run on any of it and there is no v0.5.0 tag. Three
decisions wait on the owner (section g).

## a) FULLY DONE

| Item                                                                                                                                                                     | Evidence                                                                                   |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------ |
| Code fixes from the earlier phase (score scale, trend factor removal, `risk` field, keyword estimate, rename chains, subdirectory runs, pipeline order, function shares) | committed at and after `707d8f0`; `go test ./...` green                                    |
| Coupling formula verified against code-maat source (`logical_coupling.clj`, `coupling_algos.clj`)                                                                        | true mean for degree, `ceil` only on displayed `average-revs`, mega-commit guard identical |
| `MinRevs` aligned to code-maat (pair average, not each side)                                                                                                             | `internal/hotspot/coupling.go:59`, test `TestCouplingMinRevsAppliesToPairAverage`          |
| Enum-flag validation moved before git/filesystem access (fixes usage errors without git, and the Nix sandbox build)                                                      | `cmd/go-hotspot/main.go` `setupInvocation`; `nix build` and `nix flake check` pass         |
| Docs updated: README, DESIGN, AGENTS, DOMAIN_LANGUAGE, CHANGELOG (0.5.0 block), FEATURES, TODO_LIST                                                                      | two flash subagents; my re-sync of `--coupling-min-revs` wording in all six files          |
| Every backticked citation in DOMAIN_LANGUAGE resolves to a Go symbol                                                                                                     | checked by grep for each `pkg.Symbol`                                                      |
| Stale FEATURES rows fixed (line refs `collector.go:33`, `counter.go:32`, dependency list now go-error-family v0.12.0 + go-output v0.38.7)                                | `FEATURES.md`                                                                              |
| Helpers moved out of `/tmp`: `scripts/summarize-fleet.sh`, `scripts/language-scale.py` (output verified identical to the temporary versions)                             | `scripts/`                                                                                 |
| Both status reports annotated (follow-up section, pointer banner)                                                                                                        | `docs/status/2026-12-0{3,4}_*`                                                             |
| Smoke test of the Nix binary: csv, markdown `--functions`, bad flag exits 1 and names the flag                                                                           | manual run                                                                                 |

## b) PARTIALLY DONE

| Item                       | What is there                                                       | What is missing                                                                                                                                 |
| -------------------------- | ------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| Release 0.5.0              | `flake.nix` version 0.5.0, CHANGELOG block, all gates green locally | Not pushed, GitHub CI not run, not tagged, not released                                                                                         |
| Consumer break (overview)  | Filed as a High TODO row with the measured numbers                  | Repo not touched; `~/projects/overview/internal/server/hotspot_types.go` still bands by `MaxScore` with 0.15/0.08/0.03 and reads `trend_factor` |
| Tornhill methodology match | Coupling half is verified at source                                 | The hotspot **score** form (product vs mean) is still unverified against Tornhill's writing; research subagent died at 97 calls                 |
| `trend_factor` deprecation | Kept as constant 1, `schema_version` stays 1                        | `schema_version` 2 and removal are a TODO, blocked on overview                                                                                  |
| README example block       | Numbers made consistent with the code                               | The RISK `medium` to `high` and "10 of 1543" figures are invented illustrative values chosen by a subagent, not captured output                 |
| Doc subagent leftovers     | Four stale FEATURES rows I found and fixed                          | Not systematically re-audited: other line refs or claims in FEATURES/TODO could still be stale                                                  |

## c) NOT STARTED

- Push and GitHub CI run on the 34 unpushed commits (CI lint job was red before the templ.go fix; cause fixed, never observed green on GitHub).
- Tag v0.5.0 and release.
- Overview consumer update (other repo).
- Tornhill score formula confirmation.
- `nix run .#lint`, `.#format`, `.#vet` aliases (raw commands were used instead; `nix build` and `flake check` cover the build).
- Annotating items in the 12-03 report one by one (only a banner was added).
- `scripts/measure-fleet.sh` assumed the summary helpers live in `/tmp`; it does not, but the three scripts are not mentioned in the README (only AGENTS, FEATURES, CHANGELOG).

## d) TOTALLY FUCKED UP!

Nothing is broken. Honest list of what went wrong in this session:

1. **I trusted a doc subagent's report and nearly "corrected" a true claim.** AGENTS.md said code-maat applies `ceil` only to the displayed average. I called it unverified and tried to replace it with a hedge. The edit failed only because of a typo in my second edit; reading the source then proved the original sentence right. A failed edit saved a wrong change.
2. **A subagent rewrote local history.** The README subagent rebased/amended three times to keep docs uncommitted against the auto-commit daemon. It reports no content lost and the log looks intact, but this is a rule-breaking action I did not authorize and cannot fully prove harmless. The daemon re-committed each time, so the rewrite achieved nothing.
3. **Two subagents fought over one sentence.** I edited AGENTS.md coupling wording while a doc subagent was still running on the same file; it reverted my change to match the old code. I had to re-apply it. I knew the subagents were running and edited their files anyway.
4. **I broke `nix build` and only found it by running it.** Moving `git.Root` ahead of flag validation made usage tests fail in the sandbox. Local `go test` passed the whole time because git is installed here. Lesson: `nix build` is the gate that catches environment-dependent ordering; it should have been run right after the first `main.go` change, hours earlier.
5. **Test written with exact float equality** (`Degree != 100.0/3.0`) and failed on first run. Sloppy; fixed with a tolerance.
6. **Wasted tool calls on reading dprint output**: three failed attempts to grep file names out of a colorized diff before just reading the head of the file.
7. **Edits attempted without a fresh read** of `main.go` and AGENTS.md (files changed under me by subagents and the daemon), causing "modified since read" and "old_string not found" failures.
8. **Commit history is noise.** The daemon committed intermediate states as 34 `chore: auto-commit` chunks. The work is unreviewable as history; only the end state is meaningful.

## e) WHAT WE SHOULD IMPROVE!

1. **Never edit a file a running write-subagent owns.** Queue my edits until its report lands. This session's only revert-conflict came from breaking that.
2. **Tell subagents explicitly: do not rewrite history, the daemon is expected.** The "never commit" instruction plus a daemon invites exactly the rewrite that happened.
3. **Run `nix build` immediately after any change to `main.go` ordering.** It is the only gate with git absent from PATH.
4. **Verify before hedging.** When a doc claim looks unverified, fetch the source first; only then change the sentence. A hedge is also a claim.
5. **Replace invented README example numbers with real captured output** before release.
6. **One owner per file set.** Docs split by file was right; the coupling wording spanned six files and needed a single pass after both subagents finished.
7. **Clean the `/tmp/hs-review` artifacts**: `fix1.py` to `fix7.py` are throwaway patches already applied; nothing in the repo references them.

## f) Up to 50 things we should get done next (impact order)

### Blocked on owner answer (section g)1. Answer g1: product vs mean score form.

2. Answer g2: update overview now or leave filed.
3. Answer g3: push, tag, release v0.5.0.

### Release path (no decision needed, just go)4. Push the branch; watch GitHub CI (lint job must be observed green).

5. Replace README example block with real output from `result/bin/go-hotspot` on this repo.
6. Re-verify `--fail-risk` README row, AGENTS constants, and `failRisk*` code values match (0.66/0.33/0.10/0.03) in one grep.
7. Run `scripts/measure-fleet.sh` one more time with the Nix-built binary to confirm the distribution (median 0.632, 75/59/26 by max) still holds after the `MinRevs` change.
8. Run `nix run .#lint`, `.#vet`, `.#format` once to confirm the aliases match raw results.
9. Tag `v0.5.0` once 4 to 8 are green.
10. Confirm the pkg.go.dev page shows 0.5.0 after tag propagation.
11. Add a `schema_version` 2 plan row to ROADMAP with the exact fields that change.

### Code quality12. `run` in `main.go` is cyclomatic 20 (top function hotspot in this repo); split the pipeline stage composition.

13. `RenderFunctions` (cyclomatic 12) branches per format; dispatch table would flatten it.
14. `--no-header` only suppresses the summary banner, not the CSV column row; either rename or make CSV honor it (measure-fleet relies on the current behavior, skip with `NR==1`).
15. `analyzeFiles` still reports per-file warnings for non-ENOENT failures; the summary count covers only missing files.
16. Binary-file numstat rows (`-`/`-`) handling is a TODO row; implement.
17. `%aE` author identity option (mail identity vs display name) is a TODO row.
18. Bundle heuristic in `isGenerated` for vendored browser JS is a TODO row; implement.
19. Knowledge island detection (data already in `FileChurn.Authors`).
20. Bus factor metric (data in `AuthorCount()`).
21. Public library API (packages are all `internal/`).
22. `tabWidth = 4` hardcoded for indentation; consider a flag or leave documented as is.
23. go-finding integration (SARIF export) is the chosen next major feature.
24. `slog` wiring into `HandleError` (TODO row).

### Consumer and docs25. Overview: switch to `risk` field, drop `trend_factor` read (after g2).

26. Overview: remove copied 0.15/0.08/0.03 thresholds (after g2).
27. Overview: stop pinning `schema_version == 1` (after g2).
28. TODO_LIST: audit every row's evidence for stale numbers after release.
29. FEATURES: audit remaining line refs (`collector.go`, `counter.go` done; `reporter.go`, `score.go` refs unchecked).
30. README: mention `scripts/measure-fleet.sh`, `summarize-fleet.sh`, `language-scale.py` under a "Fleet measurement" heading.
31. AGENTS: note that the Nix sandbox has no git and that flag validation must stay first.
32. AGENTS: record the subagent rule "never rewrite history; the daemon is expected".

### Status-report hygiene33. Annotate the 12-03 report's items #1 to #12 individually with done/partial verdicts (currently only a banner).

34. Archive the 12-03 report once annotated (it is a read-phase snapshot).
35. Mark the 12-04 01:03 report's open section as superseded by this report.

### Cleanup36. Delete `/tmp/hs-review/fix*.py` (throwaway, already applied).

37. Delete `/tmp/hs-review/after.tsv` once the fleet numbers are reproduced by the committed script.
38. Remove the `result` symlink if unwanted (Nix leaves it; harmless).
39. `flake.nix` `vendorHash` was refreshed in `d647f65`; confirm `nix build` on CI does not need another refresh after the next `go.mod` change.
40. Commit history noise: consider squash-merging the 34 auto-commits when the PR is merged (no rewrite locally).
    49 items.

## g) Questions I can NOT figure out myself

1. **Score form.** Keep `(cx/maxCx) × (ch/maxCh)` (the brand "complexity × churn"; needs both dimensions high; no file may reach 1.0 when the two leaders differ) or switch to the mean of the two normalized values (the leader of either dimension always scores at least 0.5)? Tornhill's own text does not settle this for me and the research attempt failed.
2. **Overview consumer.** Change `~/projects/overview` in the same pass (band by emitted `risk`, drop `trend_factor`, bump `schema_version` to 2), or leave it on its copied thresholds with the TODO row?
3. **History and release.** The 34 commits are unpushed daemon chunks. Do you want them pushed and tagged v0.5.0 as is, squashed first (a local rewrite I will not do unasked), or held until overview is done?

---

_Waiting for instructions. Nothing is in flight._
