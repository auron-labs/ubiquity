# Status

## Completed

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

## In progress

- `docs/CONTRACTS.md`: full rule inventory (86 prefs extracted from source).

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

- None.

## Next task

Wire remaining P2 prefs with real semantics (backups family,
immutable, ignorelocks, numericids, sortfirst/sortlast ordering,
log/logfile) or explicitly document deferral; `merge` stays P3.
Independent audit (2026-10-16): 39 contract rules PROVEN, 17 PARTIAL,
2 bugs found+fixed (F1 errored-dir subtree coverage, F2 ArchFix
ordering), F3 temp-scope, F4 missing-profile exit 1, F5 file://
semantics — all fixed this session.

## Environment notes

- Build reference: `cd .ref/unison-src && make` → `src/unison`.
- Run reference in tests with `UNISON=<isolated state dir>` so archives stay
  out of the synced trees.
- Build port: `go build ./cmd/unison` (binary name `unison`).

## Review fixes

- R01: Preserve descendant conflicts and atomic directory boundaries — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R02: preserve errors at the scan root.

- R02: Preserve root scan failures instead of propagating deletions — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R03: verify transferred content against its detected fingerprint.

- R03: Verify copied bytes against the detected source fingerprint — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R04: revalidate destination contents and complete directory subtrees.

- R04: Revalidate destination contents and descendants before replacement — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R05: guard metadata-only archive updates against concurrent content edits.

- R05: Guard metadata-only synchronization against concurrent content edits — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R06: use exclusive unpredictable temporary files.

- R06: Create unpredictable exclusive transfer temporary files — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R07: make archive subtree deletion literal and case-sensitive.

- R07: Delete archive subtrees using literal case-sensitive prefixes — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R08: reject synchronization paths escaping their roots.

- R08: Reject synchronization subpaths that escape their roots — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R09: reject invalid and ambiguous direction preferences before synchronization.

- R09: Validate direction and cancellation root preferences eagerly — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R10: release the SSH connection mutex when aborting a stream.

- R10: Release the SSH connection mutex after aborting a read stream — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R11: preserve archive history when roots are reversed.

- R11: Reuse synchronization history when the root order changes — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R12: represent unchanged sources fully during forced synchronization.

- R12: Use actual unchanged source state for forced synchronization — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R13: preserve archive entries beneath ignored parents.

- R13: Preserve synchronization history below ignored directories — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R14: propagate file and directory type replacements.

- R14: Stage and safely commit file, directory and symlink replacements — proven for the regression-tested scope; complete race-enabled suite and vet passed. Next task: R15: treat absent requested subpaths as absence rather than scan errors.
