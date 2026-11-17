# TODO

Ordered work toward a complete Go replacement for the declared Unison v2.53.8
scope. Updated 2026-11-17. This is an execution checklist; behavioral rules and
verification evidence remain in [CONTRACTS](CONTRACTS.md),
[STATUS](STATUS.md), [PARITY](PARITY.md), and the
[upstream coverage inventory](../test/parity/UPSTREAM.md).

Sections 1–7 record the corpus qualification of 2026-10-27 and are complete
for that scope. That is not readiness for real machines: later testing found
open defects, and the remaining work is in section 8 (see
[STATUS](STATUS.md) for current evidence and limits).

In that record, the refreshed baseline has
**360 passing / 92 failing leaf checks** (`parity-results/run-170hbogz/`). After merge, transfer recovery and initial
preference fixes, Unicode comparison, immutable paths, live xattrs and explicit
unsafe fastcheck, boolean CLI validation, silent reporting and shared prompt
input, core terminal interaction, colors, diffs, profile selection, sorting and
matching selectors, terminal job control, archive identity preferences and
permanent ignores, action logging, SSH launch preferences, diagnostics, native
moves, default-profile persistence, remote command text and Source pattern
grammar, native diagnostics, directory roots and preference-file actions, the
final complete run has **1,670 passing / 0 failing checks**
(`parity-results/run-dzmi39x3/`), including physical archive aliases. All 72
checklist items in sections 1–7 are complete for the declared scope; optional
Watchman-rs qualification is explicitly not applicable. See [completion evidence](evidence/todo-completion.json).
These runs have no skips or incomplete
checks. Watchman-rs was not requested;
the historical optional-lane report does not qualify this source revision.
Counts measure checks, not completed features or universal compatibility.

## 1. Refresh the baseline

- [x] Record the current revision, working-tree changes, toolchain versions,
  and pinned upstream revision
  `36bdb88f96477d121d5d7b49a93fc5e316b6534c` (v2.53.8).
- [x] Check the prerequisites in [README](../README.md). Run the existing full
  comparison with `python3 scripts/parity.py` using disposable replicas,
  isolated state, an unprivileged Linux environment, and real loopback SSH.
- [x] Retain `report.json`, `report.md`, raw events, and build/run diagnostics
  under `parity-results/`. Treat skipped or incomplete required checks as
  unavailable evidence, not passes.
- [x] Compare the actual failures with the documented groups: configuration
  (36), interrupted-copy recovery (2), terminal interactions (8), moves (42),
  other upstream scenarios including merges (3), and unsafe fastcheck (1).
  Investigate new failures before attributing them to later changes.
- [x] Update STATUS and PARITY with the baseline, environment, exact evidence
  paths, missing prerequisites, and any changed failure groups.

## 2. Complete merge-command integration (C-XFER-4)

- [x] Characterize upstream command selection, argument substitution, input
  and output files, exit handling, and confirmation behavior. Expand C-XFER-4
  from its deferred placeholder into source-backed observable requirements.
- [x] Trace reconciliation, propagation, reporting, backup handling, and
  archive updates. Reuse the existing replica and safe-replacement operations;
  merge decisions currently reach `propagateItem` and are skipped.
- [x] Execute configured merge commands through the normal CLI for both local
  and SSH replicas, following the characterized upstream behavior.
- [x] Safely apply merge results to both replicas, preserve required backups,
  revalidate against concurrent edits, and update archives only after the
  corresponding successful operations. Handle command failure and temporary
  file cleanup without losing original data.
- [x] Implement text-UI merge confirmation, including accepting, rejecting,
  and `confirmmerge=false`, with upstream-compatible batch behavior.
- [x] Pass the existing local/SSH `rpc-merge`, configuration merge, and
  `TestTerminalMergeConfirmation` checks. Add focused regressions for failure,
  cancellation, and concurrent edits where existing checks do not cover them.
- [x] Run affected race-enabled package tests and the full parity comparison;
  record results and preserve unrelated failures.

## 3. Complete interrupted-transfer recovery

- [x] Reproduce failures in `TestExternalCopyResume` and
  `TestBuiltinCopyResume` against the pinned reference.
- [x] Trace partial-file creation, retention, discovery, verification, and
  cleanup through the existing local/SSH transfer paths.
- [x] Match upstream local-copy bypass, remote `copyprog`/`copyprogrest`
  invocation, and built-in reuse of a verified partial prefix.
- [x] Preserve final-file integrity and archive correctness after interruption;
  reject invalid partial data and clean up staging files after success.
- [x] Pass the resume checks and focused transfer safety regressions, then run
  the full comparison and record evidence.

## 4. Close configuration and text-UI gaps

- [x] Use the fresh report to enumerate remaining configuration failures.
  Trace each preference from parsing and profile precedence to its actual
  consumer; accepting a flag alone does not establish implementation.
- [x] Fix synchronization semantics and validation before presentation-only
  differences. Keep exact exit-status, filesystem, and archive assertions.
- [x] Carry Unicode/Latin-1 comparison through names, patterns and scoped
  paths; preserve raw filename bytes over SSH and archive reloads. Verify
  against pinned normalization/composition tables with local/SSH cases.
- [x] Implement immutable parent-directory matching and overrides, retain
  archived child versions without hashing, and verify scopes, restarts and
  destructive revalidation through both local and SSH CLIs.
- [x] Implement live xattr selection, detection, propagation and persistence,
  including namespace defaults/overrides, failures/retries, schema upgrades,
  SSH transport and source-derived local/SSH regression cases.
- [x] Resolve the remaining upstream scenarios in the report, including any
  metadata or filesystem behavior outside the merge and move groups.
- [x] Characterize and resolve `fastercheckUNSAFE` explicitly. The older report
  shows an unsupported option; its name is not evidence of a default scan bug.
  Record any proposed exclusion as a pending decision instead of silently
  dropping the check.
- [x] Share input across confirmation prompts, acknowledge first-sync archive
  warnings before scanning, persist completed empty archives, and preserve
  merge diagnostics on fatal input errors. Verify local/SSH buffered answers,
  rejection, EOF, retries and existing merge PTY interactions.
- [x] Implement immediate terminal input, core per-item/proceed/review
  commands, color defaults/overrides and custom diff execution. Pass
  `TestTerminalColors` and `TestTerminalDiff` through real PTYs, with
  local/SSH argument, diagnostic, staging-cleanup and review-time edit cases.
  Preserve terminal restoration and archive checkpoints on input failure.
- [x] Complete profile key/label selection using
  `TestTerminalProfileKeyAndLabel` through real PTYs, with immediate keys,
  assignment/validation, fallback, shared input, filename lookup and correct
  positional/profile/CLI-root accumulation. Default-profile file creation
  is separately implemented and qualified in §6.
- [x] Implement sorting preferences and proceed-menu sorting using source
  priority, transfer-size estimates and temporary defaults. Preserve startup
  ordering before overrides and menu ordering after current choices. Verify
  local/SSH listing order, directory estimates and both terminal input modes.
- [x] Implement dynamic text-UI matching selectors, predicate-stack commands,
  bulk actions and filtered listings; verify filesystem and archive results
  through local/SSH CLIs and both real-terminal input modes.
- [x] Restore normal terminal settings on suspend and immediate input on
  continue, including repeated stops, profile selection and pager ownership.
- [x] Implement permanent ignores and `addprefsto`, preserving Pkl source,
  active rules after save failures, archive history and already-planned
  transfers. Verify local/SSH restarts, file roots and both terminal modes.
- [x] Implement `log` and `logfile`: startup and action records, append and
  open/write error behavior, silent reporting, merge diagnostics and SIGUSR1
  rotation. Verify local/SSH operation lifecycles and unchanged runs.
- [x] Honor source SSH argument tokenization and application-version server
  suffixes. Verify escaped spaces, literal quotes, trailing backslashes,
  suffix enable/disable and failed connection setup without replica changes.
- [x] Connect debug module filters, verbose qualifiers and timestamps to actual
  scan/reconciliation/copy data; measure scan and propagation timers. Verify
  local/SSH enable/disable, silent/terse interactions and action-log separation.
- [x] Apply `clientHostName` and `rootalias` to archive identity and reuse,
  report canonical names with `showarchive`, and preserve legacy database/WAL
  identity during upgrade. Verify root relocation, reversal and host changes
  through local/SSH CLIs, including Pkl defaults and explicit empty values.
- [x] Add focused source-derived cases where probes miss meaningful behavior.
  Update the Pkl schema and regenerate bindings if profile fields change.
- [x] Verify each behavior with focused tests and finish with the full parity
  comparison; update contracts and evidence after each completed slice.

## 5. Complete move optimization

- [x] Group the local/SSH move failures by source behavior and shared cause;
  do not treat 42 failing checks as 42 unrelated implementations.
- [x] Trace move recognition, reconciliation, propagation, and archive identity
  through the existing architecture before changing them.
- [x] Implement source candidate grouping and ordered compound copy/delete
  fallback, including conflict anchors, overrides, reloads and current-name
  diff/details. Preserve native-move identity failures for the next stage.
- [x] Implement the missing behavior while retaining conflict handling,
  concurrent-change checks, and safe fallback when a move is unavailable.
- [x] Pass the existing move scenarios, including decision counts and preserved
  file identity where asserted, plus affected safety regressions.
- [x] Run the full comparison and record remaining failures without weakening
  identity or content checks to obtain a pass.

## 6. Close scope and compatibility decisions

- [x] Create the ordinary default native profile before root validation,
  without saving CLI values or replacing existing files. Verify restart,
  interactive selection, local/SSH roots, explicit missing-profile behavior
  and write failures against the reference.
- [x] Implement Source raw `servercmd` command text and SSH argument order;
  verify shell quoting/conditions, backslashes, version suffixes and failure
  before replica changes through real SSH and a captured argv check.
- [x] Match Source PATHSPEC separators, byte-regex grammar, newline scope,
  symbolic counts, cached anchors and mapped-preference consumers. Verify
  direction precedence, missing associations and combined cancellation roots
  locally/over SSH; retain upstream attribution and license artifacts.
- [x] Preserve Source fractional timestamp comparisons, float-based direction
  choices and microsecond write behavior. Verify archive refreshes, epoch zero,
  negative-time failures and recovery locally and over SSH; assert private
  staging differences explicitly and complete the full comparison.
- [x] Preserve empty versus absent state/backup environment variables and
  missing Unix HOME startup behavior. Verify local/SSH failure boundaries,
  server exit codes, early help/version checks, backup contents and override
  precedence with real executables, then complete the full comparison.
- [x] Reuse native legacy histories relocated before their first canonical
  upgrade through validated old-path aliases. Preserve deletion history,
  reversal, restart, database/WAL identity and crossed-alias orientation;
  reject duplicates before changes and record SSH-address migration limits.
- [x] Replace placeholder help/manual output with native topics, documented
  options, aliases and embedded schema. Match Source help exit/ordering and
  output streams, reject unsupported option prefixes/`-usage`, preserve literal
  values, and verify early commands avoid state creation and Pkl evaluation.
- [x] Implement connection-only `testserver` semantics, alias/false precedence,
  quiet status, validation failures and repeat bypass without archive or data
  changes. Verify history survives restart and socket-only listeners remain
  inactive in ordinary local/SSH synchronization.
- [x] Implement native TeX/mdoc preference documentation, Source output streams,
  early-command precedence, false/presence behavior and unknown-format exits.
  Verify repeated early scalars use their last values and documentation avoids
  state/profile evaluation through both executables and the full comparison.
- [x] Export loaded per-root archive diagnostics before scanning, preserving
  normal synchronization, boolean precedence and connection-only bypass.
  Verify local/SSH host locations, private atomic writes, aborted streams,
  read-only failures and recovery; document the native format and protocol.
- [x] Reconcile directory roots and their properties, creation/deletion and
  physical canonical paths locally/over SSH. Preserve guarded deletion,
  legacy native history and copy retries; verify empty roots do not trigger
  the guard and complete the full comparison after correcting regressions.
- [x] Implement CLI `source`/`include` preference-file actions in argument
  order, preserving native Pkl settings, list/scalar precedence and final FAT
  defaults. Verify nested/optional directives, filename resolution, validation,
  initialization and early exits through both executables and the full run.
- [x] Implement native `selftest` with Source presence/false semantics, profile
  bypass, temporary roots, connection-only precedence and test-directory guards.
  Reuse the full applicable shared fixture corpus with independent contents,
  backups, metadata, counts and move-identity checks locally/over SSH, then
  qualify the complete source and harness snapshot.
- [x] Implement `retry` semantics for the text CLI and repetition,
  preserving history, configured path scope and shared input between attempts.
  Reproduce transient failures and bounded/negative retry behavior against Source.
- [x] Implement name-based owner/group identities and `numericids` selection,
  including ignored identities, unknown-ID fallback, UID/GID zero safety,
  archive persistence and matching-peer transport. Verify differing UID/GID
  namespaces through real local/SSH consumers and Source comparisons.
- [x] Implement native archive locking and `ignorelocks` handling. Verify
  contention, stale locks, failure cleanup and preservation of another run's
  lock before data changes; document centralized-history consequences.
- [x] Reject Source-private negotiation preferences and invented compatibility
  names at the public CLI, with reference/port startup comparisons.
- [x] Share archive locks across canonical/legacy symlinks to the same
  physical database; verify contention and local/SSH stale-lock recovery.
- [x] Reconcile the upstream public surface with CONTRACTS and the upstream
  coverage inventory: CLI entry points, flags and aliases, defaults, profiles,
  environment precedence, exit codes, output, persistence, and SSH behavior.
  Include raw `servercmd` command strings/quoting versus the current executable-
  path contract, ordinary default-profile creation, and legacy archive histories
  relocated before their first canonical-identity upgrade.
- [x] Give each discovered in-scope behavior an implementation and executable
  check, or an explicit unresolved status. Distinguish option inventory,
  reference-only selftests, and actual differential evidence.
- [x] Document concrete consequences of the differences in CONTRACTS §8,
  including Pkl profiles, SQLite archives, SSH protocol/root semantics, and
  transfer differences. Prepare specific acceptance choices for the user;
  complete independent implementation and verification while decisions remain
  pending. Do not assume approval or require it for routine work.
- [x] Reconcile stated platform support with actual evidence. Record GUI,
  socket transport, cross-implementation archive/wire compatibility, and other
  untested or excluded dimensions accurately; do not add platform requirements
  that the declared scope does not need.

## 7. Verify and record the final state

- [x] Format changed Go files with `gofmt` and run `git diff --check`.
- [x] Run `go build ./cmd/unison`,
  `go test -race ./internal/... ./cmd/...`, `go vet ./...`, and
  `python3 -m unittest discover -s scripts -p 'test_*.py'`.
- [x] Run `python3 scripts/parity.py` after the final relevant change. Confirm
  every required check ran and passed, including comparator sensitivity and
  the real CLI local/SSH workflows. Record unresolved failures as unfinished.
- [x] Not applicable: Watchman-rs was not requested. When qualifying it, run
  `python3 scripts/parity.py --watchman-src /path/to/watchman-rs` against a
  recorded source revision and require all three integration cases. A default
  run does not establish optional Watchman-rs coverage.
- [x] Confirm evidence matches the final source, harness, fixtures, reference,
  and execution environment, including relevant uncommitted changes.
- [x] Update STATUS, PARITY, CONTRACTS, and this checklist with actual results,
  accepted differences, and remaining limits. Keep required validation local;
  GitHub Actions is supplementary and must not gate progress.
- [x] Declare completion only for the explicit scope whose inventory and
  required checks are complete. Preserve a precise next action if work remains.

## 8. Real-machine trial readiness

- [x] Land the C-REC-20 fix so ignored children no longer trigger the
  `confirmbigdel` abort (upstream counts entries on disk before applying
  ignores, `update.ml:1964-1966`).
- [x] Run random histories to a clean 200 seeds at 20 rounds with the local
  runner (`--random-seeds`, `--random-rounds`; see
  [RANDOM](../test/parity/RANDOM.md)).
- [ ] Add an SSH variant of random histories; they currently use the local
  runner only. Run it to a clean 200 seeds at 20 rounds.
- [ ] Decide and implement crash-leftover recovery (C-PROP-6, D-8): transfer
  temps and staging directories left by a killed run, the archive lock scope
  and the move-aside window in `prop.CommitReplacement`.
  `TestQualificationCrashRecovery` must pass for the port.
- [ ] Widen the crash probe: later kill points, a directory transfer and an SSH
  destination.
- [ ] Run the corpus on the target filesystem
  ([RELEASE](../test/parity/RELEASE.md)).
- [ ] Run the scale probe at trial size
  ([PRODUCTION_QUALIFICATION](PRODUCTION_QUALIFICATION.md)).
- [ ] Run a shadow comparison of the trial pair on quiescent snapshots
  ([PRODUCTION_QUALIFICATION](PRODUCTION_QUALIFICATION.md)).
- [ ] Run a canary on one low-risk pair with restorable snapshots of both
  roots, backups enabled and `canary-check` evidence, including a second
  idle run.
