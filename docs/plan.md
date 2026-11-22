# Unison → Go: implementation plan

## Goal and scope

Port Unison's **CLI, daemon, local synchronization and SSH synchronization** to Go. Preserve its synchronization rules and preference semantics, using **Pkl configuration**, **SQLite state**, and **optional Watchman support**.

Use the modernization guide's incremental rewrite approach: establish existing behaviour, implement one small slice, then demonstrate equivalence before expanding. Do not translate OCaml's internal structure directly into Go. The relevant methodology is incorporated below; the agent does not need to read the guide separately. ([Modernization guide](https://github.com/anthropics/claude-plugins-official/blob/main/plugins/code-modernization/README.md))

No GUI, web service, plugin system, legacy archive compatibility or legacy wire-protocol compatibility.

## Fixed technology choices

| Component | Choice |
|---|---|
| CLI | `github.com/spf13/pflag`; preserve existing flag spellings through compatibility handling |
| Configuration | `github.com/apple/pkl-go`, with the official Pkl Go code generator |
| Database | `modernc.org/sqlite` through `database/sql`; direct SQL, no ORM |
| Default watcher | `github.com/fsnotify/fsnotify` |
| Optional watcher | Installed `watchman` CLI, using persistent JSON subscriptions |
| Transfers | Installed `rsync` executable |
| Remote execution | System OpenSSH, running the same Go binary remotely |
| Logging and hashing | `log/slog`, `crypto/sha256` |
| Tests | Go `testing`, native fuzzing, `github.com/google/go-cmp/cmp` |

Pin toolchain and dependency versions during setup. Do not substitute packages without approval.

Define configuration in a typed Pkl schema and generate its Go types; do not maintain duplicate handwritten models. The Pkl executable is required to evaluate native Pkl profiles and to validate converted profiles. The compatibility CLI parses Unison `.prf` profiles into the same configuration model without invoking Pkl. Preserve Unison preference meanings and document `.prf` → Pkl mappings. ([Pkl Go quickstart](https://pkl-lang.org/go/current/quickstart.html))

Use one SQLite database per profile, outside synchronized roots, with WAL enabled. Store endpoint snapshots, common synchronization state, operations and statistics. The selected driver does not require CGO. ([SQLite driver](https://pkg.go.dev/modernc.org/sqlite))

## 1. Establish a reproducible baseline

Pin an exact [Unison](https://github.com/bcpierce00/unison) revision. Keep the reference checkout unchanged; build and run it from a disposable working copy.

Verify the original and Go toolchains work before implementation. Record build commands, platform assumptions and required executables. Use only isolated test directories, archives and databases—never real user files. ([Methodology](https://github.com/anthropics/claude-plugins-official/blob/main/plugins/code-modernization/README.md))

## 2. Map public contracts into testable rules

Inventory CLI arguments, prompts, output, exit codes, configuration semantics and synchronization behaviour. Include conflicts, deletions, ignores, metadata, symlinks, interrupted transfers and subsequent runs.

In `docs/CONTRACTS.md`, give each behaviour a stable identifier and:

**Given → When → Then**, original `file:line` references, priority and associated tests.

Prioritize rules that could lose or corrupt data. Re-read the cited implementation to verify each rule; comments alone are not evidence. Flag ambiguous rules for review rather than inventing behaviour or silently fixing legacy quirks. ([Rule extraction methodology](https://raw.githubusercontent.com/anthropics/claude-plugins-official/main/plugins/code-modernization/commands/modernize-extract-rules.md))

## 3. Build the original tests and shared parity harness

Create one scenario corpus with two runners: original Unison and the Go binary. Establish expected behaviour against Unison first, then reuse those scenarios for Go.

Each scenario must provide independent copies of the same starting files, equivalent `.prf`/Pkl preferences, user responses and a sequence of edits/runs. Compare decisions, stdout/stderr, exit codes, resulting files and metadata, and behaviour after restarting.

Compare deterministic outputs exactly. Document every normalization; never mask meaningful file timestamps, conflicts or errors. Keep intentional changes—such as Pkl syntax and new statistics output—separate from parity failures.

A missing reference executable or fixture must fail the required parity run, not silently skip it. ([Transformation methodology](https://raw.githubusercontent.com/anthropics/claude-plugins-official/main/plugins/code-modernization/commands/modernize-transform.md))

## 4. Complete one end-to-end pilot

Start with two local directories and one regular file: initial synchronization, edit on either side, then an unchanged repeat run.

Exercise configuration, scanning, SQLite state, reconciliation and copying together. Record lessons before extending the implementation. Do not build every subsystem in isolation before proving a working synchronization cycle. ([Methodology](https://github.com/anthropics/claude-plugins-official/blob/main/plugins/code-modernization/README.md))

## 5. Implement small slices using TDD

After the pilot, work through conflicts and deletions, preferences and ignores, metadata and symlinks, interruption recovery, SSH, then daemon operation and statistics.

For every slice:

**Failing test → minimum implementation → passing tests → refactor → parity check → documentation → commit and push.**

Run focused tests while iterating and the complete implemented suite before declaring the slice complete. Never weaken expectations merely to make new code pass. ([Transformation methodology](https://raw.githubusercontent.com/anthropics/claude-plugins-official/main/plugins/code-modernization/commands/modernize-transform.md))

Keep the engine as **scan → reconcile → propagate**. Go decides direction, conflicts and explicit deletions; rsync only executes approved transfers. Do not delegate reconciliation to blanket `rsync --delete` operations.

Advance common synchronization state only after the corresponding operation succeeds and is verified.

## 6. Add the daemon and optional Watchman

Run the daemon in the foreground for systemd/launchd. Serialize synchronization runs per profile and coalesce repeated notifications.

Expose a Pkl setting:

- `watchBackend = "fsnotify"` — default; Watchman is not required.
- `watchBackend = "watchman"` — explicitly use installed Watchman; report an actionable startup error when unavailable.

Keep one small watcher interface feeding the same synchronization engine.

For fsnotify, register directories recursively, including newly created directories; recursion is not automatic. ([fsnotify](https://github.com/fsnotify/fsnotify))

For Watchman, use `watch-project` and a persistent JSON `subscribe` process. Respect the returned watch root and relative path. After disconnection, re-establish the subscription and perform a full rescan. ([Watchman watch-project](https://facebook.github.io/watchman/docs/cmd/watch-project))

**Events schedule scans; they never directly authorize copies or deletions.** Retain startup and periodic full scans with either backend. Test event loss, overflow, recrawls and reconnection.

Add SQLite-backed statistics for files, bytes, conflicts, errors, durations and recent operations. Use ReflectSync as an observability reference, not as the source of conflict-resolution behaviour. ([ReflectSync](https://github.com/sagemathinc/reflect-sync))

## 7. Independently verify each completed milestone

Use a fresh reviewer/session to rerun tests and parity comparisons rather than trusting implementation notes.

Save actual runner output, using `go test -count=1 -race -json ./...`. Verify that each critical rule has a test that **executed and passed**; pending or skipped tests do not count.

Try at least ten additional scenarios not used during implementation. In a disposable copy, deliberately break meaningful implementation logic and confirm tests fail. Also alter one comparison output byte to confirm the parity comparator detects it. ([Verification methodology](https://raw.githubusercontent.com/anthropics/claude-plugins-official/main/plugins/code-modernization/commands/modernize-verify.md))

Report each milestone as **proven for its tested scope**, **partly proven**, or **not proven**, with evidence and gaps. Recorded reference outputs alone are not equivalent to rerunning the original. Only the user may approve additional behavioural deviations. ([Verification methodology](https://raw.githubusercontent.com/anthropics/claude-plugins-official/main/plugins/code-modernization/commands/modernize-verify.md))

## 8. Maintain documentation and Git history

Keep three documents current:

| File | Contents |
|---|---|
| `docs/CONTRACTS.md` | Rules, original source references, scope and approved differences |
| `docs/PARITY.md` | Rule-to-test mapping, executed results, evidence and remaining gaps |
| `docs/STATUS.md` | Completed work, current slice, blockers and exactly one next task |

Commit and push after every tested slice and meaningful documentation milestone. Before ending an incomplete session, push a clearly labelled checkpoint on the working branch and record what remains failing. Never force-push or rewrite shared history.

**Done means every inventoried in-scope contract has executed test evidence, required parity checks pass, both watcher backends are tested, and remaining differences are explicitly documented and approved—not merely that the Go test suite is green.**

## Project references

- Original implementation: <https://github.com/bcpierce00/unison>
- Modernization methodology: <https://github.com/anthropics/claude-plugins-official/blob/main/plugins/code-modernization/README.md>
- Statistics and SQLite design reference: <https://github.com/sagemathinc/reflect-sync>
- Additional synchronization reference: <https://crates.io/crates/ubiquity>
