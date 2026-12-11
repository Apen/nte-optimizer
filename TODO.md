# Code quality roadmap

Audit baseline: Windows amd64, Go 1.27.5, repository revision `3008a8d`. The project is a single Go module with three commands: the MyGo desktop application, the optimizer CLI, and the passive Windows capture helper. `cmd/` holds entry points, `internal/` separates application services from domain logic and I/O, and `data/game/images/` keeps game artwork alongside game catalogs. Interface strings, optimizer settings, and recommendations have distinct owners.

The scanner has bounded inputs and staged export, the account importer writes an atomic snapshot, and exact search has an independent subset oracle. Native UI tests cover optimization, cancellation, and navigation. All seven audit actions were implemented in the follow-up. The findings below describe the audit baseline and retain the acceptance criteria for future verification.

## Priorities

P1 is a pre-release change for a confirmed data protection issue. P2 is a bounded correctness or verification improvement. P3 is maintenance work after release. Effort is relative: S is one focused change, M spans related components.

| ID | Action | Priority / category | Effort | Regression risk | Confidence | Depends on |
| --- | --- | --- | --- | --- | --- | --- |
| CQ-001 | Restrict replacement to scanner-owned exports | P1 / confirmed defect | M | Medium | High | — |
| CQ-002 | Reject unsupported saved-build schemas | P2 / confirmed defect | S | Low | High | — |
| CQ-003 | Validate build saves against one account snapshot | P2 / robustness | S | Low | High | CQ-002 recommended |
| CQ-004 | Align automated and documented release checks | P2 / verification gap | S | Low | High | — |
| CQ-005 | Localize the approximate-result warning in the UI | P2 / confirmed defect | S | Low | High | — |
| CQ-006 | Separate solver phases within the optimizer package | P3 / maintainability | M | Medium | High on structure | — |
| CQ-007 | Measure equipped-build seed preparation | P3 / investigation | S | Low for measurement | High on code path, unknown user impact | — |

## Quick wins

- [x] **CQ-002 — Reject unsupported saved-build schemas**
  - Evidence and impact: [loadLocalBuilds](internal/app/build_store.go#L390) accepts any version, [normalize](internal/app/build_store.go#L405) stamps the current version, and [SaveCharacterPriority](internal/app/build_store.go#L277) writes the result. Opening a workspace with a newer saved-build schema in an older executable can therefore erase fields during a save. Reservations also read the same file independently in [higherPriorityReservationsWithSnapshot](internal/app/build_store.go#L327). The [account snapshot loader](internal/app/account_store.go#L21) already rejects unsupported versions.
  - Approach and tradeoff: reuse one validated saved-build loader across reads and writes. Preserve supported legacy formats after checking fixtures. Report unsupported versions before normalization rather than implicitly downgrading the file.
  - Acceptance and verification: a newer-schema file remains byte-identical after a refused priority or build save. Supported workspaces still load and generate reservations. Add focused regression cases and run `go test ./internal/app`.

- [x] **CQ-003 — Validate build saves against one account snapshot**
  - Evidence and impact: [prepareLocalBuild](internal/app/build_store.go#L224) reads decoded characters via [loadBuildData](internal/app/build_store.go#L381), then reloads the account for modules, cartridges, and Arcs. A snapshot replacement between reads can mix generations, and each save decodes the account twice.
  - Approach and tradeoff: load inventory and state together once and pass the snapshot to validation. Reuse the saved-build loader from CQ-002. This establishes consistency within a save and leaves the broader question of stale UI state for a separate change if needed.
  - Acceptance and verification: preparation uses one account read for ownership and equipment checks. Cover unknown character, unavailable gear, and a valid build in `go test ./internal/app`.

- [x] **CQ-004 — Align automated and documented release checks**
  - Evidence and impact: [development](docs/development.md#L28) and [release documentation](docs/releases.md#L44) prescribe `-Quality -SmokeTest`. [check-quality.ps1](scripts/check-quality.ps1) includes pinned Staticcheck and govulncheck; [CI](.github/workflows/ci.yml#L30) runs format, vet and module checks separately, while the [release job](.github/workflows/release.yml#L60) builds and smoke-tests without `-Quality`. A successful workflow alone gives no evidence that the full documented gate ran on the release commit.
  - Approach and tradeoff: decide where the full gate runs and make the release workflow require it for the same commit, either directly or through an explicit upstream check. Keep smoke testing in the release build. Update the stale two-module wording in [development](docs/development.md#L73) and React/npm instructions in [AGENTS.md](AGENTS.md#L84) when aligning the docs with the native Go application.
  - Acceptance and verification: the maintained release procedure identifies the workflow and commands that enforce each gate. A candidate commit has a passing full quality gate and portable smoke test in Windows automation, without duplicating checks in a single workflow.

- [x] **CQ-005 — Localize the approximate-result warning in the UI**
  - Evidence and impact: [report.go](internal/desktopreport/report.go#L100) emits a hardcoded English optimality warning and the native [optimization log](cmd/nte-optimizer-mygo/optimization_log.go#L76) displays it directly. The French dialog therefore shows an English sentence for a user-facing result state.
  - Approach and tradeoff: give the warning a stable semantic code and resolve it through the English and French presentation catalogs at display time. Keep canonical diagnostic text for copied logs where tests rely on it.
  - Acceptance and verification: the same approximate result shows a localized warning in both interface languages. Copied diagnostics and the `Complete` flag retain their behavior. Add a French UI assertion and run `go test -tags mygo_nowebview ./cmd/nte-optimizer-mygo ./internal/desktopreport`.

## Intermediate work

- [x] **CQ-001 — Restrict replacement to scanner-owned exports**
  - Evidence and impact: [the scanner CLI](cmd/nte-scan/options.go#L22) accepts a directory to write JSON files. [Run](internal/scanner/scan.go#L207) passes it to the publisher, whose guard checks path shape and whose [commit phase](internal/scanner/exporter/publisher.go#L55) moves the existing directory wholesale and removes the backup after success. No check establishes that existing contents belong to the scanner. A mistaken choice of an existing directory can therefore discard unrelated files on a successful export. This follows from the source and was not exercised against real data.
  - Approach and tradeoff: keep staged replacement for recognized scan output. Before moving a directory, require positive ownership evidence for a nonempty destination and refuse unexpected entries, or preserve them explicitly. Accept new and empty destinations. Define how currently supported export generations qualify before changing behavior. A refused export is preferable to replacing unrecognized data.
  - Acceptance and verification: tests use only temporary directories. An unrelated sentinel survives a refused replacement, a recognized previous export can be updated, and a staging or commit error preserves the previous generation. Run `go test ./internal/scanner/...` and `./scripts/build-app.ps1 -BuildDirectory <fresh-directory> -SmokeTest`.

## Structural evolution

- [x] **CQ-006 — Separate solver phases within the optimizer package**
  - Evidence and impact: [blueprint_solver.go](internal/optimizer/blueprint_solver.go) holds geometry traversal and cache keys, pool reduction, assignment scheduling, worker aggregation, and leaderboard retention. Those concerns change for different reasons, and the current file makes the phase boundaries difficult to trace. This is a maintainability issue; no ranking bug follows from file size.
  - Approach and tradeoff: after recording current behavior, move geometry and caching, assignment work, and leaderboard logic into focused files within `internal/optimizer`. Retain the package and private contracts. Extract one phase at a time and avoid altering candidate order, ties, prune conditions, synchronization, or scoring. Follow the same rule for `internal/app/optimizer_service.go`: split around tested responsibilities only when related work needs it.
  - Acceptance and verification: exact oracle comparisons, approximate top-K and equipped-candidate tests, cancellation and progress tests still pass. Compare representative benchmark results before and after with `go test ./internal/optimizer -run '^$' -bench Blueprint -benchmem`. Investigate any repeatable regression before accepting the split.

## Investigation

- [x] **CQ-007 — Measure equipped-build seed preparation**
  - Evidence and impact: [optimizeTunedWithArc](internal/app/optimizer_service.go#L439) constructs the equipped-build seed before passing a context into search. [currentBuildSeed](internal/app/current_build_seed.go#L14) uses a bounded traversal and returns an empty result both when it cannot reconstruct a layout and when it reaches its visit cap. This obscures why a candidate was omitted. The audit established neither meaningful delay nor a case where an actual equipped build hits the cap.
  - Approach and tradeoff: use a focused dense-layout benchmark and characterize cancellation and cap exhaustion. If confirmed, pass context into preparation and distinguish the outcomes internally while retaining the cap and preserving the existing fully reconstructed seed. Avoid tuning limits before measurement.
  - Acceptance and verification: record a benchmark baseline and a reproducible synthetic case for cancellation and each relevant outcome. If code changes follow, retain equipped-candidate coverage and run `go test ./internal/app ./internal/optimizer`.

## Order and baseline

1. Complete CQ-001 and rerun the portable Windows build before tagging.
2. Land CQ-002 and CQ-003 as small persistence changes, then CQ-004 and CQ-005 independently.
3. Keep the solver split and investigation separate from a release or a change to ranking behavior.

- Passed: `go test ./...`, the formatting check, tagged `go vet`, and `go mod tidy -diff`. Vet and tidy were verified with a workspace-local Go cache after the shared cache returned an access error.
- Passed separately: Staticcheck v0.8.2 and govulncheck v1.8.0 with `mygo_nowebview`, built from cached module sources. The offline wrapper stopped when `go run @version` attempted a module metadata lookup, so the wrapper itself did not complete.
- Passed: the local Windows package build in a fresh output directory, including tagged Go tests, synthetic replay through the packaged scanner, archive and checksum creation, and startup smoke test.
- Not covered: live capture against the game, a manual visual review of all pages, race-enabled tests (the local Windows C toolchain is unavailable), performance benchmarking, or an end-to-end remote release. The audit sampled core flows and representative tests across packages, with an independent Astra review of application storage, optimizer preparation, and the desktop UI. It is not a full scan protocol, damage formula, or security audit.

## Implementation verification

- Passed on the implementation: `go test ./...`, the full quality gate, tagged Go tests, packaged scanner replay, archive and SHA-256 checks, and startup from the ZIP. The startup script passed when run separately with a workspace-local temporary directory after the combined command stalled in the smoke phase with the default temporary directory.
- The optimizer split preserves all 35 declarations after normalizing line endings. Alternating before and after runs with `-bench Blueprint -benchmem` showed no consistent timing regression, with stable allocation counts for the fast, compiled, and bounded cases. The new `BenchmarkCurrentBuildSeedDense` measured 0.215–0.228 ms/op over three runs on the audit machine. This is a synthetic reference point. The visit limit remains unchanged.
- The Windows workflow changes were checked locally with the same quality and packaging commands. Remote CI, live capture, race-enabled tests, and an actual release remain unverified.
