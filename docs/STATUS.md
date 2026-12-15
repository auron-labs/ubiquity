# Status

## Current state — 2026-12-14

The qualification record dated 2026-10-27 covers the declared corpus and
bounded model only; it is not a production or real-machine qualification.
This section covers changes since that qualification, the evidence collected
so far and open defects.

### Merged since the corpus qualification

| Change | Content |
| --- | --- |
| #38 | Clean-main baseline under `test/parity/baselines/2026-11-04/`; the parity suite timeout defaults to 60m and `--timeout` overrides it |
| #34 | Independent post-sync invariants in both shared runners (`test/parity/invariants.go`, [INVARIANTS](../test/parity/INVARIANTS.md)) |
| #37 | `scripts/shadow.py` and `scripts/qualification.py` (manifest, canary-check, soak, scale); [PRODUCTION_QUALIFICATION](PRODUCTION_QUALIFICATION.md) |
| #35 | Seeded random differential histories (`test/parity/random_test.go`, [RANDOM](../test/parity/RANDOM.md)) and the engine fix for C-META-2 (synchronized versus unsynchronized modification times). Archive schema 5 and wire protocol `unison-rs/0.12.0` |
| #36 | `scripts/release_matrix.py` and the release-only crash probe `TestQualificationCrashRecovery` behind build tag `qualification` ([RELEASE](../test/parity/RELEASE.md)) |
| #39 | `confirmbigdel` follows upstream's emptied-path rule (C-REC-20): entries matching `ignore` count as present, and an archived requested path that is now absent is emptied whatever its type. The wire protocol is now `unison-rs/0.13.0` |
| [#40](https://github.com/auron-labs/ubiquity/pull/40) | Current-state documentation and a CI update: unit race tests run on Ubuntu with Pkl 0.32.1; the Docker parity job has a 75-minute CI limit |
| [`b9b3ba5`](https://github.com/auron-labs/ubiquity/commit/b9b3ba5dc595002d2e16a8a555c31b8466fd593e) | Local development tool pins and a mise build task, plus hk and lint configuration |
| [`996691d`](https://github.com/auron-labs/ubiquity/commit/996691d87c469c09925ad159dfb8b6740191921e) | Direct Unison `.prf` profile loading and a `prf-to-pkl` migration command ([Configuration](../README.md#configuration)) |
| [#41](https://github.com/auron-labs/ubiquity/pull/41) | Reconciliation rows show statuses for both replicas; new files are labeled on the side where they were created |

### Evidence

Full parity runs used Docker, real loopback SSH and the pinned reference 2.53.8,
in a disposable Linux VM (8 vCPU, 16 GB, kernel 6.8, Docker 29.7.0).

| Run | Commit | Result |
| --- | --- | --- |
| `run-bnfo78o4` | `a527dbd` (#38 and #34) | 1,672 passed, 1 failed, 0 skipped. The failure is `TestFractionalTimes/modern-epoch-time-write`: the port timed out after 30 s during a single-file local copy |
| `run-vnt_9g32` | `a527dbd` | 1,673 passed, 0 failed, 0 skipped |
| `run-_ozm5mjq` | `4cc9f10` (#35) | 1,692 passed, 0 failed, 0 skipped |
| `run-f1kl3h9u` | `1a87162` (local merge of `4cc9f10` and the #36 branch) | 1,692 passed, 0 failed, 0 skipped |
| `run-zm9nh_8y` | `362e681` (main after #36) | 1,692 passed, 0 failed, 0 skipped |
| `run-u62ji3oh` | `3d5b26b` (local merge of `362e681` and the #39 branch; its tree is identical to main `14557fc`) | 1,704 passed, 0 failed, 0 skipped |
| `branch-corpus-20261214T222321Z` | `efc53b3` (upstream text-UI output) | 1,740 passed, 0 failed, 0 skipped, 0 incomplete |
| `random-local-200x20-20261214T230447Z` | `623d035` | `TestRandomHistories`, seeds 1–200 at 20 rounds: 200 passed |
| `random-ssh-200x20-20261214T225136Z` | `623d035` | `TestRandomHistoriesSSH`, seeds 1–200 at 20 rounds: 200 passed |

The default random histories (seeds 1–3, 12 rounds) are part of the full runs
from `run-_ozm5mjq` on. The release-only crash probe is not part of any default
run. The last three rows ran on a 7-CPU Linux workstation with Docker 29.7.2,
not the disposable VM; the two 200-seed runs ran only the named test, in four
50-seed shards of the parity image.

On `14557fc` the host checks pass: `go vet ./...`,
`go vet -tags qualification ./test/parity`,
`go test -race -count=1 ./internal/... ./cmd/...` (every package with tests;
`TestSSHSync` skips without loopback SSH), 17 Python tests and `gofmt`.

### Open defects and unexplained results

1. **Crash leftovers (C-PROP-6, D-8).** `TestQualificationCrashRecovery`
   passes for the reference and fails for the port. After SIGKILL during a local
   transfer the restart exits 0, the files arrive with identical bytes and a
   further run is idle, but a transfer temp from the killed run stays.
   Start-up cleanup (`TempCleanup` in `internal/replica/local.go`; server
   equivalent `tempCleanup` in `internal/server/server.go`) removes only regular
   files older than 30 days and never directories, so a killed directory copy
   leaves its staging directory permanently. Related, from reading the code:
   - The archive lock is held only while opening the archive and around each
     transaction (`Open` and `Tx` in `internal/state/archive.go`), not for the
     whole run, so two runs of one pair can overlap. Upstream locks for the
     whole run.
   - `prop.CommitReplacement` (`internal/prop/replace.go`) moves the original
     destination aside under a temp name when it or its replacement is a
     directory. A kill between its two renames leaves the original only under
     that name; the next run reports a conflict; and if the original is a
     regular file older than 30 days, start-up cleanup deletes it. Upstream
     writes `DANGER.README` and refuses to start in that state (`files.ml`).
2. **Unexplained hang.** The single failure in `run-bnfo78o4` did not recur in
   the five later full runs or in 300 local repetitions of that test. The local
   copy path runs `rsync` without a timeout (`CopyFile` in
   `internal/prop/prop.go`).
3. **Random histories.** On `623d035`, seeds 1 to 200 at 20 rounds pass in
   both the local and the SSH lane. Seed 61 had exposed the C-REC-20 difference
   fixed in #39. Higher seeds have not been run.

### Not established by any evidence

- Synchronization between two real hosts (only loopback SSH in one container).
- Filesystems other than the container's.
- Scale beyond a 20-file plus 1 MiB smoke run.
- A watch-mode soak longer than about 8 seconds.
- The filesystem matrix, ENOSPC, network-fault and two-host probes listed in
  [RELEASE](../test/parity/RELEASE.md).
- Watchman-rs for this revision.
- Privileged ownership changes.
- A macOS build: `internal/state/lock.go` uses `unix.O_PATH`, which does not
  compile there.

### Next task

Choose the design for crash leftovers (item 1). It must cover directory
staging leftovers, the lock scope and the move-aside window in
`CommitReplacement`.

## Historical record: corpus qualification — 2026-10-27

TODO implementation and verification are complete for the declared Linux
local/SSH scope. Final run `parity-results/run-dzmi39x3/` has **1,670 passing,
zero failed, skipped or incomplete checks**, terminal package pass and actual
runner exit 0. It includes comparator sensitivity, all 36 bounded-model pairs,
real CLI/PTY workflows, source-derived fixtures, native/reference selftests,
named ownership, retries and physical archive-alias locking.

All 233 selected execution inputs match commit `f6b92ae` and frozen image
`sha256:0abd2598c4265d741de8f609884b71891bb68e349f24575a50b2660bb773472d`.
Source digest: `3aaa3b8a3ac2bb49a5c828e1800808a4b2b62b1a975b3cf63a3faae577a2967d`.
Final host build, complete race suite, vet and six Python tests pass, using
Go 1.26.0, pinned Pkl and umask 022. Logs, toolchain details and fingerprints
are retained beside the report. [Completion evidence](evidence/todo-completion.json)
records exact hashes and scope; [SCOPE-AUDIT](SCOPE-AUDIT.md) records the public
inventory, indirect consumers and adoption choices. Protocol 0.11.0 requires
matching peers; archive schema 4 preserves named identities.

Watchman-rs, other platforms and privileged ownership remain unqualified.
Pending acceptance choices in CONTRACTS §8 are not assumed approved and do
not block this authorized implementation/verification. The following notes
retain earlier results and failures; their then-pending work is superseded by
this final record.

## Follow-up evidence

Physical archive-lock follow-up: canonical/legacy symlinks now use the resolved
database's lock, preventing aliases from bypassing held/stale markers. All 68
focused lock and identity checks pass; both new local/SSH alias refusals fail
against the earlier binary. The first focused rerun exposed an independent
reference fixture bug: the first printed archive could belong to the remote
host. It now selects the client's explicit root identity before writing the
client lock. Host race, build and vet checks pass. Ownership full run
`run-lhudgfgx` completes with **1,634 passing, zero failures/skips/incomplete**,
runner exit 0; all 232 inputs match committed snapshot `55186b0` and its frozen
Docker image. The final run above additionally qualifies physical locks.

Public CLI audit follow-up: removed private negotiated preferences and
nonexistent compatibility option names. All 62 focused private-option and
manual-topic leaf checks pass without failures/skips/incomplete checks,
including 34 new refusals against both executables. CLI unit tests pass.
The final full run above includes this change.

Ownership follow-up (2026-10-27): native named/numeric identities, destination
lookup, schema-4 migration and protocol 0.11.0 are implemented. All 85 focused
ownership and upstream local/SSH leaf checks pass without failures or skips;
24 new cases cover files/directories, default/explicit names and numeric mode
across distinct real UIDs/GIDs. Server-only nss_wrapper lookup fixtures follow
[cwrap's documented environment interface](https://cwrap.org/nss_wrapper.html);
they do not grant chown privileges. Four original name-mode probes fail against
the pre-change Go binary, confirming sensitivity. Expanded directory probes
initially failed only at test cleanup because the remote user owned their
directories; cleanup now runs through that user after assertions. Native race,
build and vet checks pass. Full snapshot run `run-lhudgfgx` subsequently
completed with 1,634 passes and no failures/skips/incomplete checks.

Retry and archive locking follow-up (2026-10-27): `TestFailedPathRetry` and
`TestArchiveLockLifecycle` pass all 14 leaf checks in the pinned Linux Docker
image, including real SSH. Native state/session tests pass under the race
detector; the complete host race suite passes with the pinned Pkl executable
and umask 022. Build, vet and all six Python report tests pass. An initial
host run used a broken mise Pkl shim; another exposed two existing fixtures'
assumption of umask 022 under the shell's 077. Those failed invocations do not
establish compatibility. The earlier full retry attempt `run-84s7n3so` was
interrupted by an execution-environment restart: retained evidence has 1,580
passed checks, zero failures/skips and one incomplete check, with no package
completion. Its recovered report explicitly remains incomplete. Later complete
runs qualify retry, ownership and audit work; the interrupted attempt is not
counted as passing evidence.

## Project baseline (historical)

- **Baseline (plan §1)**: reference Unison pinned to tag `v2.53.8`
  (`36bdb88f96477d121d5d7b49a93fc5e316b6534c`), checked out at `.ref/unison-src`
  (gitignored, disposable). Built from source with OCaml 4.14.1 + ocamlfind via
  top-level `make` (text UI; lablgtk3/dune GUI intentionally skipped — out of scope).
  Verified working: `src/unison -version` → `unison version 2.53.8 (ocaml 4.14.1)`;
  a two-directory `-batch` sync copies a new file correctly.
- Toolchain pinned: Go (go.mod `go 1.26.0`, auto-toolchain), Pkl `0.32.1` via mise,
  deps: pflag v1.0.10, pkl-go v0.14.0, modernc.org/sqlite v1.60.1,
  fsnotify v1.10.1, go-cmp v0.7.0. Required executables: `pkl`, `rsync` (3.2.7),
  `ssh` (OpenSSH 9.6), `sqlite3` (debug only), `watchman` (optional; absent).
- Go module `github.com/aaronflorey/unison-rs` initialized; directory layout created.

## Implementation history (completed)

Entries below record each slice's state at the time, including failures and
work then outstanding. The final qualification above supersedes those
historical pending statuses without deleting their evidence.

- **2026-10-27 Native selftest**: `selftest` presence bypasses profiles/Pkl;
  false performs ordinary sync, while true runs the shared propagation,
  backup, link, unsafe-fastcheck, move and SSH RPC fixtures. Test-name guards
  precede fixture changes. In-place fixture edits preserve inode/mode; assertions
  cover contents, backups, metadata, operation counts and move identity. All 21
  executable checks pass. Full run `run-b9vi8ma8`: **1,596 passing / 0 failing
  checks**, zero skips/incomplete, runner exit 0; all 221 execution files match
  the image. Host build, race tests, vet and six Python tests pass. Protocol
  0.10.0 requires matching peers. The remaining consumer audit identified
  retry, numeric owner/group mapping and archive-lock behavior for investigation.
- **2026-10-27 Preference-file actions**: `source`/`include` apply Source-style
  fragments in argument order after the native Pkl profile. Nested/optional
  directives, filename fallback, scalar/list precedence, validation, profile
  creation and early exits are exercised by 44 executable checks. Full run
  `run-1dbw477s`: **1,575 passing / 0 failing checks**, zero skips/incomplete,
  runner exit 0. All 211 execution files match the image. This run also qualifies
  the corrected directory-root guard from `9874040`. Host race tests, build,
  vet and six Python tests pass. Later shared-fixture/selftest changes require
  their own qualification.
- **2026-10-27 Directory roots**: roots retain their own properties/history;
  missing roots are created or deleted through ordinary reconciliation and
  `confirmbigdel`. Physical canonicalization resolves symlinks before `..` and
  rejects missing/inaccessible ancestors. Protocol 0.9.0 returns the physical
  remote path. Older native histories recover omitted directory-root rows.
  All 44 local/SSH lifecycle checks pass. Full run `run-hsdor14t` found an
  empty-directory deletion-guard regression; the corrected guard passes 124
  focused checks covering roots, timestamp failures, logging, copy retries and
  the new preference-file actions. Full qualification of the correction remains
  pending; the failed snapshot is retained. Host race checks pass.
- **2026-10-27 Archive diagnostics**: `dumparchives` exports each loaded
  archive before scanning and continues synchronization. Local/SSH lifecycle
  checks cover empty/history exports, per-host state, overrides, connection-only
  bypass and failure recovery. Native JSON preserves metadata and arbitrary
  filename bytes; private atomic writes and bounded SSH streams retain old
  dumps after failure. Protocol 0.8.0 requires matching peers. Full comparison:
  **1,487 passing / 0 failing checks**, zero skips/incomplete
  (`parity-results/run-y6q3v3n4/`); all 203 execution files matched the image.
  Host race checks, build, vet and six Python tests pass. Canonical-root work
  remains outside this qualified snapshot.
- **2026-10-27 Preference documentation commands**: `prefsdocs` emits native
  TeX on stderr; `prefsman short|full` emits mdoc on stdout. Precedence,
  presence/false behavior, unknown formats and last scalar values match Source.
  These commands exit before profiles/state; native text includes the embedded
  Pkl schema. All 32 new executable checks pass; full comparison: **1,482
  passing / 0 failing checks**, zero skips/incomplete
  (`parity-results/run-8u72dyw2/`). Host race tests, build, vet and diff checks
  pass. All 197 execution files matched the image. Archive-dump work is outside
  this snapshot.
- **2026-10-27 Connection-only diagnostics**: `testserver` connects and
  validates preferences without loading archives, scanning or copying files.
  Alias/false precedence, quiet modes, failed SSH, restart history and repeat
  bypass are exercised. Socket-only `listen` remains inactive during ordinary
  sync. All 13 new comparisons pass; full comparison: **1,450 passing /
  0 failing checks**, zero skips/incomplete (`parity-results/run-563pzgg5/`).
  Host race tests, build, vet, six Python tests and diff checks pass. All 194
  execution files matched the image. The suite now permits 25 minutes overall
  after the preceding run used 1,151 seconds; CLI commands still have 30 seconds.
- **2026-10-27 Help and native manual**: help now prints documented options
  on stdout, stops parsing immediately and exits 2. Argument diagnostics
  preserve their original spelling and stream. GNU double-dash forms, bare
  dashes and `-usage` are rejected; required option values retain their bytes.
  Eleven native manual topics, options, aliases and the annotated Pkl schema
  replace the placeholder. All 56 new executable checks pass; full comparison:
  **1,437 passing / 0 failing checks**, zero skips/incomplete
  (`parity-results/run-1rw2rpn_/`). Host race tests, build, vet and diff checks
  pass. All 192 execution files matched the frozen image. Auxiliary modes
  remain open and are labeled pending in help.
- **2026-10-27 Relocated legacy histories**: pre-upgrade archives can be
  discovered through aliased old paths without replacing the database or
  losing deletion history. Metadata validation, duplicate refusal, crossed
  alias orientation and open-WAL identity are retained. Eight new unit cases
  and 24 new local/SSH CLI checks pass; full comparison: **1,381 passing /
  0 failing checks**, zero skips/incomplete (`parity-results/run-81216ois/`).
  Session/state race tests, host build, vet, six Python tests and diff checks
  pass. All 189 execution files matched the frozen image. Earlier SSH
  connection addresses and aliases without old paths remain unqualified.
- **2026-10-27 Environment presence**: empty `UNISON` fails state creation
  instead of selecting the home-directory default. Server and normal startup
  retain distinct exit codes. Missing Unix HOME without UNISON fails before
  argument parsing. Empty central-backup environment overrides select the
  working directory and suppress later defaults. All 26 new executable cases
  pass; full comparison: **1,357 passing / 0 failing checks**, zero
  skips/incomplete (`parity-results/run-5qntzq2w/`). Host race tests, vet and
  build pass. All 188 execution files matched the frozen image; subsequent
  legacy-relocation work is outside this snapshot.
- **2026-10-27 Fractional timestamps**: synced comparisons truncate each
  floating-point timestamp to integer seconds before applying tolerance.
  Older/newer choices and move ranking use Source float values; writes retain
  the pinned runtime's microsecond precision and negative-fraction failures.
  Full comparison: **1,331 passing / 0 failing checks**, zero skips/incomplete
  (`parity-results/run-tvum6ckk/`); all 20 new local/SSH cases pass. Host race
  tests, vet, build and six Python tests pass. All 187 execution files matched
  the frozen image. Private failed-transfer staging differences are asserted
  explicitly. The subsequent environment work is outside this snapshot.
- **2026-10-27 Source pattern language**: last space-delimited associations,
  ASCII trimming, byte-regex syntax/classes/escapes and symbolic repetitions
  now follow the reference. Cached anchor behavior and missing-association
  failure are preserved. Direction precedence and all matching cancellation
  roots reach their actual consumers. Protocol 0.7.0 requires matching scan
  semantics. Full comparison: **1,311 passing / 0 failing checks**, zero
  skips/incomplete (`parity-results/run-2f4hvyh_/`); all 78 new checks pass.
  Host build, full race suite, vet, six Python tests and diff checks pass.
  All 183 execution files matched the image; later attribution-only headers
  are separately certified with unchanged bodies. Upstream notices and the
  missing license artifact are retained. Fractional timestamps, remaining
  public-surface decisions and final-audit gates remain open.

- **2026-10-27 remote command text**: configured `servercmd` now uses Source
  space/backslash splitting and remote-shell interpretation, including quotes,
  conditions and version suffixes. SSH wrappers receive Source argument order.
  Full comparison: **1,233 passing / 0 failing checks**, zero skips/incomplete
  (`parity-results/run-server-command-recovered/`); all 12 new checks pass.
  A live full-corpus container was adopted after the original runner vanished;
  its complete events and observed exit code 0 regenerated the reports. The
  earlier `run-1acom60t` attempt remains explicitly incomplete. All 179 compared
  source/harness files match the image. Host build, affected race tests, vet,
  six Python tests and diff checks pass. Scope closure and final-audit gates
  remain open.

- **2026-10-27 default-profile persistence**: fallback invocation now creates
  a private `default.pkl` backed by a local embedded schema before root
  validation. It retains existing profiles and leaves CLI values temporary;
  saved edits and roots work after restart and through interactive selection.
  Explicitly naming a missing `default` still exits 1; creation failures are
  fatal. Full comparison: **1,221 passing / 0 failing checks**, zero skips or
  incomplete checks (`parity-results/run-7wfl1m_a/`). All ten added executable
  checks pass; all 179 compared source/harness files match the image. Host
  build, affected race tests, vet and diff checks pass. This resolves D-1's
  ordinary persistence gap, while native Pkl syntax and scope/final-audit
  decisions remain open.

- **2026-10-27 native moves**: the four native propagation/reversion cases
  preserve inode identity and relocate common archive history before applying
  root properties. Only typed EXDEV selects copy/delete fallback; other rename
  failures stop safely. Directory-child properties remain pending for the next
  sync. Selected-path parent permissions/xattrs and Source's decomposed-name
  post-rename failure are covered locally and over SSH. Protocol 0.6.0 requires
  matching Go peers. Full comparison: **1,211 passing / 0 failing checks**,
  zero skips/incomplete (`parity-results/run-bagme4j6/`). All 177 compared
  source/harness files match the image. Full host race tests, build, vet,
  six Python tests and diff checks pass, including reversed-root history,
  post-scan edits and injected rename/property failures. Actual cross-device
  filesystems and optional Watchman-rs are not qualified. Scope closure and
  final completion/push gates remain open; a green corpus is not universal
  compatibility.

- **2026-10-27 move grouping and compound fallback**: creates/deletes now
  form one decision before overrides, with source conflict anchoring,
  annotations, time choices and current-name diff/details. Ordered ordinary
  subactions preserve each successful archive checkpoint and stop on failure.
  Full comparison: **1,167 passing / 34 failing checks**, no new failures,
  skips or incomplete checks (`parity-results/run-3s0z_dm9/`). Eight prior
  fallback-only failures are resolved; 16 new local/SSH grouping checks and
  eight terminal diff checks pass. All upstream move decisions/counts and
  replica data match; 34 native-move count/identity failures remain. All 175
  source/harness files match the image. Host units, affected race checks and
  vet pass. Native rename/common-history relocation and final-audit gates
  remain open.

- **2026-10-27 diagnostics and phase timers**: module filtering, verbose
  qualifiers, case sensitivity and timestamps now drive real scan, reconciliation
  and copy diagnostics. Timers measure collecting changes and propagation;
  terse/silent suppression and debug/log-file separation match the source.
  Full comparison: **1,135 passing / 42 failing checks**, no new failures,
  skips or incomplete checks (`parity-results/run-udj5r431/`). All configuration
  checks now pass, along with 42 new local/SSH diagnostic comparisons and a
  new decision-parser sensitivity regression. All 170 source/harness files
  match the image. Host units, affected race checks, vet and comparator
  sensitivity tests pass. Remaining failures: moves 42. Public-surface and
  final-audit gates remain open; counts do not establish universal parity.

- **2026-10-27 SSH launch preferences**: `sshargs` now follows source
  space/backslash tokenization with literal quotes; `addversionno` selects
  an executable suffixed with the client's application `X.Y` version,
  independently of wire compatibility. D-10 is resolved. Full comparison:
  **1,087 passing / 47 failing checks**, no new failures, skips or incomplete
  checks (`parity-results/run-l9r9kosa/`). All six new comparisons pass,
  including real OpenSSH argument handling and versioned-server selection.
  All 166 source/harness files match the image. Host units, affected race
  checks and vet pass. Remaining: diagnostics configuration 5, moves 42.

- **2026-10-27 action logging**: `log`/`logfile` now produce startup,
  transfer, merge, failure and summary records, including silent and unchanged
  runs. Append/create permissions, open/write errors, canonical action roots
  and SIGUSR1 rotation follow the reference; relative names preserve the
  raw-path reopening behavior, including `UNISON=.`. Full comparison:
  **1,079 passing / 49 failing checks**, no new failures, skips or incomplete
  checks (`parity-results/run-1mjvwyld/`). Ten added local/SSH comparisons
  pass. All 164 source/harness files match the image. Host units, affected
  race tests, vet and six Python tests pass. Remaining: configuration 7,
  moves 42; diagnostics, SSH preferences and scope/final-audit gates remain.

- **2026-10-27 permanent text-UI ignores**: `I`/`N`/`E` now persist literal
  rules while preserving original Pkl expressions, profile links/permissions
  and archive history. `addprefsto` works through CLI and profiles; write
  failures require acknowledgement while retaining active rules. Reused
  settings share interactive state. Source-derived glob parsing and empty-root
  pruning preserve dotfile, exception and already-planned transfer behavior.
  Protocol 0.5.0 rejects older peers with incompatible scanning semantics.
  Full comparison: **1,067 passing / 51 failing checks**, no new failures,
  skips or incomplete checks (`parity-results/run-lbgmyg3p/`). All 145 added
  comparisons pass; all 159 compared source/harness files match the image.
  Host units, affected race checks, vet, native Pkl source/link/concurrency
  checks and six Python tests pass. Remaining failures: configuration 9,
  moves 42. Logging/diagnostics, moves and scope/final-audit gates remain open.

- **2026-10-26 canonical archive identities**: `clientHostName` and
  `rootalias` now control archive reuse and stable replica orientation;
  `showarchive` reports canonical names and upstream diagnostic hashes.
  SSH supplies the server's own hostname/resolved root using protocol 0.4.0.
  Pkl and compiled defaults preserve explicit empty hostname overrides;
  bindings were regenerated. Legacy archives upgrade through symlinks that
  retain the original database/WAL files. Full comparison: **922 passing /
  51 failing checks**, zero skips/incomplete checks and no new failures
  (`parity-results/run-9b6ybi86/`). Four existing configuration failures are
  resolved; all 38 added comparisons pass. All 150 compared source/harness
  files match the image. Host units, affected race checks, vet and Python
  tests pass. Remaining failures: configuration 9, moves 42. Permanent
  ignores, remaining preferences, moves and scope decisions are unfinished.

- **2026-10-26 terminal suspend/resume**: immediate-input mode restores
  saved terminal settings before stopping with `SIGTSTP`, rearms handling
  and resumes immediate input on `SIGCONT`, and preserves pager ownership.
  All 12 new real-terminal checks pass, including repeated stops and profile
  selection followed by synchronization. Full comparison: **880 passing /
  55 failing checks**, no skips/incomplete checks or new failures
  (`parity-results/run-jwzxw73n/`). Remaining failures: configuration 13,
  moves 42. All 146 compared source/harness files match the image. Host units,
  session race tests, vet and Python report tests pass. Permanent ignores,
  remaining preferences, moves and scope decisions remain unfinished.

- **2026-10-26 text-UI matching**: dynamic selectors and predicate-stack
  operations now drive bulk direction actions, diffs/details, discard and
  filtered listings. Bulk actions preserve the current row; discarded paths
  retain their archive state. All 144 added local/SSH and real-terminal
  comparisons pass. Full comparison: **868 passing / 55 failing checks**, no
  skips/incomplete checks (`parity-results/run-w1ce00wu/`), unchanged failures
  (configuration 13, moves 42). All 145 compared source/harness files match
  the image. Host units, session race tests, vet and Python tests pass.
  Permanent ignores, suspend/resume and scope decisions remain unfinished.

- **2026-10-26 reconciliation sorting**: sorting preferences now control
  listing/propagation order with source priority, physical path ordering and
  selected-action sizes. Directory estimates include retained archive data.
  Startup sorts recommendations before overrides; proceed-menu name/size,
  new-first toggle, defaults and reverse commands sort current choices.
  Full comparison: **724 passing / 55 failing checks**, zero skips/incomplete
  and no new failures (`parity-results/run-35x5fii2/`). All four existing
  sorting failures and all 44 added comparisons pass. All 142 compared image
  files match the worktree. Host units, affected race tests, vet and Python
  tests pass. Remaining failures: configuration 13, moves 42. Matching,
  permanent ignores, suspend/resume and scope decisions remain unfinished.

- **2026-10-26 profile selection and invocation**: `-i` now evaluates Pkl
  profile metadata, displays labels/roots, assigns and validates keys, and
  shares buffered input with synchronization prompts. It preserves source
  bypass/fallback rules, default-profile invocation, profile-first positional
  arguments, root accumulation and existing-filename precedence. Full
  comparison: **676 passing / 59 failing checks**, zero skips/incomplete and
  no new failures (`parity-results/run-kj6qw7t9/`). The original profile PTY
  failure and all 56 added comparisons pass. All 139 compared image files
  match the worktree. Host units, affected race tests, vet and Python tests
  pass. Remaining failures: configuration 17, moves 42. Advanced UI commands
  remain open, along with D-1's default-profile creation/persistence question.

- **2026-10-26 core text UI, colors and diffs**: terminal input now accepts
  immediate keys and restores settings on exit. Core per-item direction,
  navigation/revert, skip and proceed/review flows work through the real CLI.
  Color overrides/defaults and local/SSH custom diffs match the exercised
  source behavior, including quoting, live local edits, stderr/exit/signal
  diagnostics, paging and staging cleanup. First-sync history and matching
  entries checkpoint before item prompts; archive refreshes cannot overwrite
  reconciled versions. Full comparison: **619 passing / 60 failing checks**,
  zero skips/incomplete and no new failures (`parity-results/run-wvsxw8dt/`).
  All five targeted terminal failures and all 58 added comparisons pass.
  All 136 compared image source/harness files match the worktree. Host units,
  affected race tests, vet and Python report tests pass. Remaining groups:
  configuration 17, profile selection 1, moves 42. Advanced text-UI commands
  remain open too; this is not complete text-UI qualification.

- **2026-10-26 shared prompt input and archive initialization**: interactive
  first-sync warnings now require acknowledgement; EOF/refusal leaves history
  uninitialized, and completed empty syncs persist initialization. Confirmations
  share one reader and distinguish input failure from explicit rejection.
  Fatal merge-confirmation input retains diagnostic files without advancing
  archive history. The local contact banner now respects `contactquietly` too.
  Full comparison: **556 passing / 65 failing checks**, zero skips/incomplete
  and no new failure (`parity-results/run-rnbn54au/`). Both existing failures
  and all 14 new local/SSH cases pass; all eight merge PTY checks remain green.
  Host units, affected race tests, vet and Python reporting tests pass.
  Remaining groups: configuration 17, terminal 6, moves 42. Per-item navigation,
  raw terminal input, colors, diff and profile selection remain unfinished.

- **2026-10-26 boolean CLI validation and silent reporting**: `dumbtty` is
  a boolean CLI option; malformed boolean literals fail parsing before
  opening replicas. Silent runs retain conflict rows and path errors.
  Both previously failing comparisons pass. Full comparison: **540 passing /
  67 failing checks**, zero skips/incomplete and no new failures
  (`parity-results/run-278i4853/`). Host units, affected race tests, vet and
  all six Python reporting tests pass. Remaining groups: configuration 19,
  terminal 6, moves 42. Shared interactive input and startup warnings remain
  unfinished.

- **2026-10-26 explicit unsafe fastcheck**: `fastercheckUNSAFE` is implemented
  as an opt-in, default-false preference. New files receive typed path/length
  identities; copies still verify transferred bytes against the current
  source. Pseudo provenance persists in schema-3 archives, with transactional
  schema-1/2 upgrades. The original failure, its SSH counterpart, 20 new
  local/SSH cases and both configuration inputs pass. Full comparison:
  **538 passing / 69 failing checks**, zero skips/incomplete
  (`parity-results/run-l01fhnm5/`). No new failure. Final affected race tests,
  host units, Python tests and vet pass. Remaining: configuration 21,
  terminal 6, moves 42. No default-scan change or scope exclusion was used.

- **2026-10-26 live extended attributes**: opt-in xattrs now flow through
  detection, reconciliation, copying, property updates, revalidation,
  transactional SQLite schema upgrades and versioned SSH. All 24 new
  local/SSH cases pass, including namespace defaults/overrides, binary values,
  directory subtrees, read-only staging, POSIX ACL xattrs, followed targets,
  merges, failed-write retries and the pinned namespace-marker quirk.
  Full comparison: **514 passing / 70 failing checks**, zero skips/incomplete
  (`parity-results/run-8sgwffrc/`). Both existing xattr failures are resolved;
  no new failure. Final affected race tests, host units, Python tests and vet
  pass. Remaining: configuration 21, terminal 6, moves 42, unsafe fastcheck 1.

- **2026-10-26 immutable paths**: matching directories retain existing
  archived child versions without content hashing; additions, deletions,
  parent overrides and direct file scopes follow the pinned source.
  Destructive revalidation checks archived content, link targets, types,
  subtrees and selected metadata. Full comparison: **488 passing / 72 failing
  checks**, zero skips/incomplete (`parity-results/run-qhot5i8p/`). All 22 new
  local/SSH cases pass; both existing immutable failures are resolved and no
  new failure appears. Final affected race tests, host unit tests and vet pass.
  Remaining: configuration 23, terminal 6, moves 42, unsafe fastcheck 1.

- **2026-10-26 Unicode/Latin-1 comparison**: pinned upstream normalization
  and filename composition now flow through scanning, reconciliation,
  archive spelling, path scopes and byte-oriented patterns. The versioned
  SSH codec preserves arbitrary filename and symlink-target bytes. Full
  comparison: **464 passing / 74 failing checks**, zero skips/incomplete
  (`parity-results/run-hwa_rz5u/`). All 24 new local/SSH cases pass; two
  existing failures are resolved with no new failure. Affected race tests,
  host unit tests, Python tests, vet and table reproduction pass. Remaining:
  configuration 25, terminal 6, moves 42, unsafe fastcheck 1. Linux coverage
  does not establish macOS Unicode-sensitive behavior.

- **2026-10-26 preference defaults/validation**: native Pkl and CLI FAT
  defaults now preserve explicit overrides; `newer` works without `times`,
  `older` still requires it, cancellation values identify roots, invalid
  `repeat` exits 3, and size limits use logical property lengths. Full
  comparison: **438 passing / 76 failing leaf checks**, zero skips/incomplete
  (`parity-results/run-vqtjlbeg/`). All 26 new local/SSH cases pass. Ten
  existing failures are resolved, including both remaining atomic-directory
  scenarios; no new failure. Remaining groups: configuration 27, terminal 6,
  moves 42, unsafe fastcheck 1. Preference consumer tracing is in PARITY.

- **2026-10-26 interrupted-transfer recovery**: both reference/port external
  and built-in resume checks pass, including real SSH and local bypass.
  Remote transfers retain stable partial files, select `copyprogrest`, verify
  built-in prefixes, and preserve full source/destination checks before
  replacement and archive updates. Final slice comparison: **402 passing /
  86 failing leaf checks**, zero skips/incomplete
  (`parity-results/run-q050e3_h/`). No new failure; both recovery failures
  are resolved. Focused race tests also reject corrupt prefixes and external
  output, symlink staging and changed prefix lengths.

- **2026-10-26 merge integration**: C-XFER-4 is implemented and exercised
  through the real local/SSH CLI and PTYs. All 30 source-derived merge cases,
  eight merge confirmation/acceptance cases, configuration merge and SSH
  `rpc-merge` pass. Latest full run: **400 passing / 88 failing leaf checks**,
  zero skips/incomplete (`parity-results/run-wk7s1g7o/`). Four baseline failures
  are resolved; remaining groups are configuration 35, recovery 2, terminal 6,
  moves 42, other upstream 2 and unsafe fastcheck 1. Details and host service
  skips are recorded in [PARITY.md](PARITY.md).

- **2026-10-26 baseline refresh**: recorded clean starting revision,
  host toolchains and pinned reference in [PARITY.md](PARITY.md).
  Full Docker comparison finished: **360 passing / 92 failing leaf checks**,
  zero skipped/incomplete. Reports and raw evidence are retained under
  `parity-results/run-170hbogz/`. All six documented failure groups were
  reproduced with the same counts; report recovery details are in PARITY.
  Watchman-rs was not requested. Next: implement and verify C-XFER-4 merges.

- **2026-10-23 Watchman-rs follow-up**: built the supplied clean checkout
  `7205acf8b1292222be719673d8a09800437d8ffb`. `--watchman-src` now builds it
  inside the parity environment and requires three real event/synchronization/
  safety-rescan cases. The backend uses an explicit `WATCHMAN_SOCK` directly
  to avoid the Rust CLI's persistent-stream buffering. Native watch/daemon
  race tests passed three repetitions without skips; final full parity is
  362 passing / the same 92 failing checks. See [PARITY.md](PARITY.md) for
  evidence, the pre-fix red cases and remaining platform/coverage limits.
- `docs/CONTRACTS.md`: full rule inventory (86 prefs extracted from source).
- **2026-10-22 resumption**: checkout fast-forward checked against GitHub;
  base `c496412ae5968d5279a5f1a787aa409db8417bb7` was already current.
  Implemented C-XFER-3 backup selection/exclusion, host-local and central
  retention, current-version stashing, naming and scan exclusions through
  the real local/SSH entry points. New safety checks retain the live file
  when a backup fails and remove incomplete newly created backup copies.
  Full-port verification remains in progress: the pre-change complete
  Docker run had **315 passing / 132 failing leaf checks**, no skipped or
  incomplete checks (`parity-results/run-ttograch/report.json`). This is
  executable evidence of unfinished behavior, not an environment blocker.
  Final run: **359 passing / 92 failing leaf checks**, zero skips/incomplete;
  all **32 backup-related local/SSH scenarios passed**. Evidence and remaining
  failure groups: [PARITY.md](PARITY.md),
  `parity-results/run-stb793wm/report.json`. Current internal race suite:
  169 passing events, no failures, four explicitly documented service/backend
  skips. No complete-port or independent-verifier claim is made.

## Completed (continued)

- **Pilot slice (plan §4)**: Pkl schema `pkl/Unison.pkl` + codegen into
  `internal/prefs`; pflag CLI with single-dash compat and all pref names
  registered (aliases + removed-pref errors); flat-path scan +
  update-detection (`internal/scan`) incl. fastcheck stamp/mtime/size rules
  and the DST ±3600s / synced ±1s tolerances; reconcile engine
  (`internal/recon`) with the full one-sided/both-updated matrix, covering
  semantics for created/deleted/conflicting subtrees, prefer/force/partials
  overrides, nodeletion/noupdate/nocreation/maxsizethreshold cancellation;
  propagation (`internal/prop`): rsync-to-temp + rename with pre-rename
  checkNoUpdates, props application by `perms` mask / times / owner / group;
  per-action archive writes in SQLite (`internal/state`, per-replica rows);
  confirmbigdel emptied-path abort in batch mode; exit codes 0/1/2/3.
- Tests: 13 session-level E2E + 8 pred tests, all green.
- **SSH roots (plan §6, C-XFER-2)**: `internal/replica` Target
  abstraction with `Local` (existing fs behaviour) and `SSH` (spawns
  `sshcmd [sshargs] [-l user] [-p port] host -e none '<servercmd> -server'`
  speaking newline-delimited JSON — ops: ping/scan/lstat/fingerprint/
  readFile/writeTemp/rename/removeTmp/mkdir/symlink/removeAll/setprops/
  tempCleanup/quit; 256 KiB base64 chunks). `internal/server` rewritten
  as the stateless JSON-RPC fs server (stdout = frames only, stderr =
  diagnostics). Scan/fingerprint/propagation all routed through Target;
  archive stays initiator-side (SQLite). Roots: plain path, `file://`,
  `ssh://[user@]host[:port]/abs` (`socket://` rejected). `rsync` fast
  path only when both roots local. Verified end-to-end against real
  `ssh localhost` (loopback ed25519 key): push, pull, deep-tree, delete,
  no-op; 3 SSH parity scenarios green (`TestSSHCorpus`).

- **Daemon mode + statistics (plan §6)**: `internal/daemon` foreground
  loop (systemd/launchd-style, no forking) — immediate startup sync,
  then strictly serialized reruns triggered by watcher notifications
  (200 ms debounce coalescing; `Stale` ⇒ immediate full rescan), the
  `repeat` poll interval, or the `watchScanInterval` safety rescan
  (armed only while a watcher is active). Events only schedule scans —
  `session.Run` reconcile still decides what propagates. Both local
  roots watched (`internal/watch`: fsnotify recursive incl. newly
  created dirs, tmp-files filtered; watchman via `watch-project` +
  persistent `-j -p` subscribe, reconnect ⇒ Stale); `ssh://` roots are
  poll-only. `watchBackend = "none"` disables watchers; watcher startup
  failure is a fatal actionable error. Activation: non-empty
  `-repeat <N|watch|watch+N>` or new `-daemon` bool pref (added to
  `pkl/Unison.pkl` + regenerated `Profile.pkl.go`; both imply batch).
  SIGINT/SIGTERM cancels via `signal.NotifyContext` → returns the last
  COMPLETED run's exit code (an in-flight run interrupted by shutdown
  is not counted). Statistics (`internal/state` `runs`/`ops` tables):
  one `runs` row per completed run (ts, duration_ms, files, bytes,
  conflicts=skipped, errors=failed, exit_code) + one `ops` row per
  recon item (action copy|delete|setprops|conflict|problem, direction
  arrow, bytes, status ok|skip|fail) — best-effort, written in
  `session.Run`/`propagateItem`. Fixed latent bug: CLI overrides for
  camelCase schema prefs (`watchbackend`, `watchscaninterval`,
  `clienthostname`, `movesexperimental`) previously failed as "unknown
  preference" — `fieldByTag` now folds case.
- Tests: `internal/daemon` — watch-driven propagation (poll=1h, file
  on A synced to B in <1 s via events), poll-only (`repeat=1` +
  `watchBackend=none`), watchman end-to-end (binary present), sqlite
  `runs`/`ops` row assertions, debounce-coalescing + Stale unit test,
  `ParseRepeat` table test — all green, incl. `-race -count=3` and the
  full parity corpus (`TestCorpus`/`TestSSHCorpus`). Manual checks:
  `-daemon`, `-repeat 1`, `-repeat watch`, `-watchscaninterval 2`
  (rescan triggers observed), `-watchbackend none`, profile
  `daemon = true`, SIGTERM clean shutdown, `runs`/`ops` verified with
  sqlite3, ssh:// root skipped for watching.

## Blockers

See [Open defects](#open-defects-and-unexplained-results) in the current state
section. CONTRACTS §8 and SCOPE-AUDIT record pending adoption choices
separately.

## Next task

See the current state section above; it names the one next task.

## Environment notes

- Build reference: `cd .ref/unison-src && make` → `src/unison`.
- Run reference in tests with `UNISON=<isolated state dir>` so archives stay
  out of the synced trees.
- Build port: `go build ./cmd/unison` (binary name `unison`).

## Review fixes

R01–R31 are committed, pushed and opened as individual stacked PRs. See [REVIEW_FIXES.md](REVIEW_FIXES.md) for links and final executed evidence. The implemented fixes are proven for the tested scope; the full port remains partly proven.

- R01: Preserve descendant conflicts and atomic directory boundaries — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R02: Preserve root scan failures instead of propagating deletions — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R03: Verify copied bytes against the detected source fingerprint — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R04: Revalidate destination contents and descendants before replacement — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R05: Guard metadata-only synchronization against concurrent content edits — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R06: Create unpredictable exclusive transfer temporary files — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R07: Delete archive subtrees using literal case-sensitive prefixes — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R08: Reject synchronization subpaths that escape their roots — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R09: Validate direction and cancellation root preferences eagerly — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R10: Release the SSH connection mutex after aborting a read stream — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R11: Reuse synchronization history when the root order changes — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R12: Use actual unchanged source state for forced synchronization — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R13: Preserve synchronization history below ignored directories — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R14: Stage and safely commit file, directory and symlink replacements — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R15: Treat missing requested subpaths as absence during scanning — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R16: Match case-insensitive paths while preserving replica filenames — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R17: Preserve destination permission bits outside the sync mask — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R18: Translate Unix special permission bits and apply them after chown — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R19: Finalize directory properties after staging their children — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R20: Update followed symlink targets while preserving the links — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R21: Synchronize regular-file roots instead of dropping their updates — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R22: Exclude interrupted transfer files and staged directories from scanning — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R23: Register fresh fsnotify watches after directory recreation — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R24: Require successful Watchman initialization and subscription at startup — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R25: Rescan and reconnect after Watchman recrawls and stream failures — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R26: Subscribe to Watchman directory and symlink changes — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R27: Synchronize SSH stderr writes and diagnostic snapshots — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R28: Parse Unison-compatible integer preference literals consistently — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R29: Preserve filesystem error classification across the remote protocol — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R30: Preserve raw root selectors when canonicalizing endpoint paths — proven for the regression-tested scope; complete race-enabled suite and vet passed.

- R31: Refuse ambiguous duplicate legacy synchronization archives — proven for the regression-tested scope; complete race-enabled suite and vet passed.
