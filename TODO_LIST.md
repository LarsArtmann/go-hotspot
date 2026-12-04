# TODO List

> Short-term, actionable, bounded work items, verified against the actual code.
> For long-term vision and unrefined ideas, use ROADMAP.md.
> Items are ranked by impact. Status is verified, not assumed.

## Status legend

| Status           | Meaning                                                     |
| ---------------- | ----------------------------------------------------------- |
| 🔴 `TODO`        | Not started. Needs doing.                                   |
| 🟡 `IN_PROGRESS` | Actively being worked on.                                   |
| 🔵 `BLOCKED`     | Cannot proceed, external dependency or decision needed.     |
| 🟢 `DONE`        | Completed. Remove from this list and log in `CHANGELOG.md`. |

## High Impact

| Task                                                                                                                         | Status    | Impact | Effort | Evidence                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| ---------------------------------------------------------------------------------------------------------------------------- | --------- | ------ | ------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| go-finding integration: emit insights as `go-finding.Finding`s (SARIF export, LSP diagnostics, remediation-pipeline routing) | 🔴 `TODO` | High   | 1-2d   | Chosen as the next major feature (2026-09-15). Full assessment + mapping in ROADMAP "go-finding integration". Makes go-hotspot the third external dependency — decision already made by Lars.                                                                                                                                                                                                                                                                                                              |
| Update the overview consumer to the new `risk` field or the new thresholds                                                   | 🔴 `TODO` | High   | 1h     | Overview's `hotspot_types.go` (other repo, same owner) still duplicates the pre-0.5.0 absolute band thresholds (0.15/0.08/0.03) and bands each project by `MaxScore`; on the max-normalized scale most projects (75 of 160 measured) reach 0.66 or more, so it will read mostly high or critical. go-hotspot now emits a per-file `risk` field in JSON/CSV; switch to it, and drop the `trend_factor` read (constant 1 now). Blocked on owner answer to the open question in the 2026-12-04 status report. |

## Medium Impact

| Task                                                                                                  | Status    | Impact | Effort | Evidence                                                                                                                                                                                                                    |
| ----------------------------------------------------------------------------------------------------- | --------- | ------ | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Wire structured logging (`slog`) into `HandleError` + `.WithContext` on analysis errors               | 🔴 `TODO` | Med    | 1h     | `go-error-family` v0.10.0 has `WithContextAny` but no `slog.Logger` is wired in `main()`. Adding context keys has no observable benefit without structured logging. ROADMAP: "Structured logging with slog".                |
| Detect bundled/vendored JS as generated (bundle heuristic in `isGenerated`)                           | 🔴 `TODO` | Med    | 2-4h   | Bundled browser JS in repositories (e.g. `docserver/static/*.js`, ~22k estimated cyclomatic) outranks all real code under `--ext auto`. `isGenerated` (`cmd/go-hotspot/main.go`) only knows generated headers and suffixes. |
| Binary-file commits (`-\t-` numstat rows) drop out of commit counts; decide and document              | 🔴 `TODO` | Med    | 30min  | `splitNumStat` rejects non-numeric add/del counts, so commits touching only binary files vanish from `Commits`, churn, and coupling. Decide whether that is intended and document it.                                       |
| Consider `%aE` (author email) in addition to `%aN` for author identity                                | 🔴 `TODO` | Med    | 30min  | `%aN` (mailmap-resolved, collector.go) merges name variants; two people sharing a name across different emails still count as one author.                                                                                   |
| Raise `schema_version` to 2 once overview no longer reads `trend_factor`, and drop the constant field | 🔴 `TODO` | Med    | 1h     | `internal/report/reporter.go` pins `schema_version: 1` and emits `trend_factor: 1` only so schema-1 consumers keep decoding; overview pins `== 1` (see the High Impact overview row).                                       |

## Completed (log in CHANGELOG.md, then remove)

- ~~Add `dprint.json` config~~ — 🟢 `DONE` (`dprint.json` present, dprint is the configured formatter).

## Low Impact

| Task                                                                           | Status    | Impact | Effort  | Evidence                                                                                                                                                          |
| ------------------------------------------------------------------------------ | --------- | ------ | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Replace `analyzeFiles` filtering-by-deletion with an explicit filtered history | 🔴 `TODO` | Low    | 2h      | `analyzeFiles` (`cmd/go-hotspot/main.go`) mutates `history.Files` as its filter mechanism; an explicit filtered history would remove the shared-map side effects. |
| Public library API (currently all packages are `internal/`)                    | 🔴 `TODO` | Low    | 2-3d    | ROADMAP item: go-hotspot is a CLI tool, not an importable library; `examples/` only work within the module.                                                       |
| Knowledge islands / real bus factor                                            | 🔴 `TODO` | Low    | 2-3d    | ROADMAP item: per-author data exists (`git.FileChurn.Authors`) but no per-file concentration metric is computed.                                                  |
| Add `SPDX-License-Identifier` headers                                          | 🔴 `TODO` | Low    | 10min   | No SPDX headers in source files.                                                                                                                                  |
| Track Go 1.26.5 race detector bug                                              | 🔴 `TODO` | Low    | Ongoing | `go test -race` needs `-gcflags=all=-l`. Remove workaround when Go is patched.                                                                                    |
