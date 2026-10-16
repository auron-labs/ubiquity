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

## Blockers

- None.

## Next task

Write CONTRACTS.md (rules with citations), then the parity harness
(plan §3): scenario corpus + dual runners + comparator.

## Environment notes

- Build reference: `cd .ref/unison-src && make` → `src/unison`.
- Run reference in tests with `UNISON=<isolated state dir>` so archives stay
  out of the synced trees.
- Build port: `go build ./cmd/unison` (binary name `unison`).
