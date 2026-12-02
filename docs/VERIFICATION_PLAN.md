# Verification and Repair Plan

A plan for an agent to test this port against upstream Unison v2.53.8 and fix
every behaviour difference it finds. Read `AGENTS.md` first; its rules apply
throughout. Written 2026-11-24.

## 1. Goal and definition of done

`cmd/unison` must behave like upstream Unison v2.53.8 for every recorded case,
on Linux, for local roots and for `ssh://` roots. macOS is not required and is
not tested by this plan. Done means:

- Every recorded case replays with zero mismatches.
- Every difference that remains is a numbered decision in `docs/CONTRACTS.md`
  section 8, with a reason, and has a case that pins the port's behaviour.
- `go build ./...`, `go vet ./...`, `gofmt -l`, `golangci-lint run` and
  `go test -race ./internal/... ./cmd/...` pass, with no skipped test counted
  as a pass.
- `scripts/dry_run_compare.py` produces an empty plan diff for each profile in
  the dry-run corpus (section 7).

## 2. Method

The method is adapted from
[rust-anything](https://github.com/erkamyaman/rust-anything), a tool for
proving a rewrite matches its original. Its tooling targets Rust and does not
support OCaml sources, so use its rules and keep this repository's Go harness
(`test/parity/`). The rules:

1. **The original is the oracle.** Expected behaviour comes only from running
   the pinned upstream binary. Never write an expectation by hand or from
   memory of how Unison works.
2. **Record from the outside.** A case is: argv, environment, stdin, profile
   files and the starting replica trees going in; stdout, stderr, exit code and
   the resulting replica trees coming out. Add a second run of the same
   command to each case, because the archive's content is only observable
   through what the next run decides.
3. **Run the original twice per case.** Whatever differs between the two runs
   is noise. Changed values (times, temp names, pids) become narrow wildcards.
   Reordered lines and differing line counts are never accepted silently:
   decide whether order is part of the contract, write the decision down, and
   keep the wildcard as narrow as possible. Normalise in the case, never in the
   port.
4. **One unit at a time, lowest dependency first.** Finish and gate a unit
   before starting the next.
5. **A mismatch is a bug in the port.** Fix the port, never the recording.
   Never widen a wildcard or tolerance to make a mismatch go away.
6. **Translate faithfully first.** When fixing, follow the structure, ordering
   and error paths of the upstream OCaml. Make it idiomatic Go only after the
   cases pass, then replay again. Do not redesign during a fix.
7. **Errors stay errors.** Where upstream reports an error and continues or
   exits with a code, the port does the same. No `panic` on a path upstream
   handles.
8. **Passing tests prove only what was recorded.** After adding cases for a
   behaviour, break the port once on purpose and confirm the replay goes red.
   A case that cannot fail is deleted or fixed.
9. **Stop when stalled.** Three fix attempts on one case with no progress:
   stop editing, write what is known in `HANDOFF.md`, move to the next unit.

## 3. What is already known

Observed on 2026-11-24 on a darwin/arm64 machine with Go 1.27.4. This plan
runs on Linux, so re-measure everything there in Phase 0; treat these as leads
to confirm, not as conclusions.

**The failing dry run.** Output of an earlier run is in `.tmp/`:

- `.tmp/ref.raw.txt` starts `Unison 2.54.0 (ocaml 5.4.1)`. The script's default
  reference is whatever `unison` is on `PATH` (`scripts/dry_run_compare.py`,
  `--ref-bin`), which here is Homebrew's 2.54.0, not the pinned 2.53.8.
- `.tmp/port.raw.txt` ends with
  `remote stderr: fish: Unknown command: /Users/aaronflorey/Code/ubiquity/bin/unison-go -server`
  and `.tmp/port.plan.txt` is empty. The port starts the remote server using
  its own local absolute path: `internal/replica/ssh.go:112` calls
  `os.Executable()` and `ssh.go:122` sends that path to the remote host.
  Upstream sends the bare name `unison` unless `servercmd` is set. Not yet
  reproduced in a test.
- `docs/CONTRACTS.md` D-5 records that the port speaks its own JSON-lines
  protocol to its own `-server`. So even with the path fixed, the port cannot
  sync with a host that has only upstream Unison installed. D-9 records that
  `ssh://host/path` is absolute rather than home-relative. Both are listed as
  intentional and both break profiles that work with upstream. See decisions
  A-1 and A-2 in section 4.

**Unit tests fail on macOS.** `go build` and `go vet` pass.
`go test ./internal/... ./cmd/...` fails in four packages, 20 top-level tests:

- `internal/session`: 15 failing tests, then a nil-pointer panic at
  `merge_test.go:184` that aborts the package, so later tests never ran.
  Groups: case-insensitive names (`case_paths_test.go`), archive files and
  identity (`archive_identity_test.go`, `archive_order_test.go`,
  `archive_checkpoint_test.go`, `archive_dump_test.go`), action log
  (`actionlog_test.go`), destination changed after scan
  (`destination_verification_test.go`), merge.
- `internal/replica`: 3 failing tests (unix socket path length, `/var` versus
  `/private/var`, inaccessible parent).
- `internal/trace`: 1 (uses `/dev/full`, absent on macOS).
- `internal/xattr`: 1 (`invalid argument`).

Several of these come from tests that assume Linux, and macOS is out of scope.
What matters is which of them also fail on Linux: the archive, action-log,
destination-change and merge failures are the ones to check first.

**The Linux baseline may be stale.** `test/parity/baselines/2026-11-04`
records 1670 pass, 0 fail in Docker at revision 158b25e. It has not been
re-run. `test/parity/MISMATCHES.json` has an empty `expected_failures` list.

**Coverage gaps.** `internal/recon` has 112 lines of tests for 1089 of source;
`internal/core` 134 for 1417; `cmd/unison`, `cmd/prf-to-pkl`,
`internal/testcases` and `internal/version` have none. The parity corpus has
about 84 scenarios in `TestCorpus` and 131 test functions; seven tests skip
when loopback SSH is unavailable.

**Other observations.** The reference source is not checked out (`.ref/` is
absent). `bin/unison-go` was older than the source when checked.
`bin/unison-go -version` prints `0.1.0`. The parity Dockerfile installs Pkl
0.32.1 while `mise.toml` pins a different version. `docs/STATUS.md` lists open
defects (crash leftovers, archive lock held per transaction, an `rsync` call
with no timeout) and a claim that the macOS build fails, which is now false.

## 4. Decisions

A-1 to A-3 were settled by the project owner on 2026-11-24. A-4 is a default.
Record each as a row in `docs/CONTRACTS.md` section 8.

- **A-1. Wire compatibility (settled).** The port does not have to sync with a
  remote that runs upstream `unison -server`. Keep D-5, but the port must find
  its own server the way upstream does (bare command name, `servercmd`
  honoured), must fail with a clear message when the remote program is not
  this port, and the dry-run and parity tooling must install the port on the
  remote side.
- **A-2. `ssh://host/path` meaning (settled).** Follow upstream: one slash is
  relative to the remote home, two is absolute. Retire D-9, because the same
  `.prf` must mean the same thing in both programs.
- **A-3. Platforms (settled).** Linux only. Do not spend time making tests
  pass on macOS and do not claim anything about macOS in the final report.
- **A-4. Every other row D-1 to D-11.** Default: keep only where upstream
  behaviour cannot be observed from outside (archive file format, hash
  algorithm, temp file names). Anything a user can see in output, exit codes,
  or resulting files is brought back to upstream behaviour.

## 5. Phase 0: establish ground truth

Do not change port code in this phase.

1. Create a worktree and branch. Do not touch another session's checkout.
2. Get the reference: clone upstream tag `v2.53.8`, check it is commit
   `36bdb88f96477d121d5d7b49a93fc5e316b6534c`, into `.ref/unison-src`. This is
   also the source to read when fixing. Build the Docker image
   `unison-parity:2.53.8` from `test/parity/Dockerfile`. If Docker is not
   available, build natively (`make tui`, needs OCaml) to get
   `.ref/unison-src/src/unison` and use `--local`. Confirm the binary prints
   `2.53.8`. If neither Docker nor an OCaml toolchain is available, stop and
   report what must be provisioned.
3. Rebuild the port with `mise run build`. Check the build's own exit status.
4. Run and save full output, not filtered output, under a new directory in
   `parity-results/`:
   - `go test -race ./internal/... ./cmd/...`
   - `python3 scripts/parity.py` (Docker), or with a native reference
     `UNISON_REF_BIN=.ref/unison-src/src/unison python3 scripts/parity.py --local`
   - `uv run python -m unittest discover -s scripts -p 'test_*.py'`.
5. Fix the measuring tools before trusting them:
   - `scripts/dry_run_compare.py` must refuse a reference whose `-version` is
     not 2.53.8, and must take the port binary's freshness seriously (build it
     or fail when it is older than the source).
   - If any test panics (one did at `merge_test.go:184` on macOS), fix it far
     enough that the rest of its package's tests run and report.
6. Audit the harness with rule 8: for each existing parity test file, break the
   port in the area it covers and confirm it fails. List tests that cannot fail.
7. Write `docs/PORT_MAP.md`: one row per unit in section 6 with state (`open`,
   `claimed`, `done`), case count, failing case count, and the
   upstream source files it corresponds to. This file is the plan of record.
   Regenerate the counts from test output; never type them by hand.

Exit: the reference binary verified, every suite's true pass and fail
counts recorded, each failure labelled `port defect`,
`test defect` or `unknown`.

## 6. Phase 1: unit by unit

Units in order. Finish a wave before starting the next. Upstream files are
under `.ref/unison-src/src/`.

| Wave | Unit (package) | Upstream source to read |
|------|----------------|-------------------------|
| 1 | `internal/version`, `internal/trace`, `internal/xattr` | `uutil.ml`, `trace.ml`, `xattr` code in `props.ml` |
| 1 | `internal/pred` | `pred.ml`, `ubase/rx.ml`, `globals.ml` |
| 1 | `internal/prefs`, `internal/cli`, `cmd/prf-to-pkl` | `ubase/prefs.ml`, `uicommon.ml`, `main.ml`, `strings.ml` |
| 2 | `internal/scan` | `update.ml`, `fingerprint.ml`, `fileinfo.ml`, `props.ml`, `case.ml`, `name.ml` |
| 2 | `internal/state` | archive handling in `update.ml`, `lock.ml` |
| 3 | `internal/recon` | `recon.ml`, `common.ml` |
| 4 | `internal/prop` | `transport.ml`, `files.ml`, `copy.ml`, `stasher.ml`, `os.ml` |
| 4 | `internal/replica`, `internal/server` | `clroot.ml`, `remote.ml`, `terminal.ml` |
| 5 | `internal/core`, `internal/session`, `cmd/unison` | `uitext.ml`, `uicommon.ml`, `transport.ml`, `update.ml` |
| 6 | `internal/daemon`, `internal/watch` | repeat handling in `uitext.ml`, `fswatch.ml`, `fswatchold.ml` |

For each unit:

1. **Claim** it in `docs/PORT_MAP.md`.
2. **List the surface.** From the upstream source, list every preference, flag,
   message, exit code and branch the unit owns. Read the code, including its
   error branches; do not rely on the manual alone.
3. **Add cases** until every item on that list is exercised by at least one
   recorded case run through the real binaries. Sources of inputs, in order:
   upstream's own tests and selftest (`test.ml`), the manual's examples, the
   error paths (missing root, unreadable file, bad preference value, failed
   transfer, interrupted run), and the trap list below.
4. **Replay** and fix one failing case at a time: run that case until it
   passes, then run the whole suite. Each fix gets a regression test beside the
   source as well as the parity case.
5. **Gate.** The unit is done when: every case matches;
   `gofmt`, `go vet`, `golangci-lint` and `go test -race` pass; no `panic`,
   ignored error or `TODO` sits on a path upstream handles; the break-once
   check was done for the new cases; `docs/CONTRACTS.md` matches the behaviour.
6. **Record** the result in `docs/PORT_MAP.md`, commit, and update
   `HANDOFF.md` with: current wave, next unit, what is red and why. Point to
   files; copy nothing.

Trap list, to turn into cases wherever the unit touches them:

- Names: non-ASCII, combining characters (NFC versus NFD), names differing only
  in case. Cover case-insensitive behaviour on Linux with `ignorecase true`
  and, where a mount is available, a vfat root (`scripts/release_matrix.py`).
- Names with spaces, newlines, leading dashes, trailing dots, 255-byte names,
  deep paths.
- Symlinks (dangling, to directories, loops), `links` and `follow`.
- Permissions, `perms`, `dontchmod`, owner and group, read-only directories.
- Times: `times`, `fastcheck`, sub-second and whole-second mtimes, files
  changed within the same second as the scan.
- Empty files, files over 4 GiB (sparse), files changing during transfer.
- Preference precedence: default, profile, `include`/`source`, command line;
  repeated list preferences; abbreviated and unknown flags; boolean and
  tri-state forms.
- Ignore patterns: `Name`, `Path`, `BelowPath`, `Regex`, `ignorenot`, and
  patterns with braces and classes.
- Every conflict shape in `recon.ml`: file against directory, delete against
  change, props only, both created, plus `prefer`, `force`, `nocreation`,
  `nodeletion`, `noupdate` and their partial forms.
- Archive states: none, one side missing, stale, roots swapped, host renamed,
  interrupted previous run with temp files left behind.
- `ssh://` roots: relative and absolute paths, `servercmd`, `sshargs`, port,
  user, a remote login shell that is not POSIX (fish), a missing remote binary.
- Exit codes 0, 1, 2 and 3 for each way of reaching them.

## 7. Phase 2: whole-program replay

1. **Dry-run corpus.** Build at least ten disposable profiles under
   `test/parity/` with generated replica trees, covering local-to-local and
   local-to-ssh. For SSH use loopback SSH or a container running `sshd` with
   both binaries installed. `scripts/dry_run_compare.py` must give an empty
   plan diff for each. Never point the script at a real profile or a real
   host: it contacts the profile's roots.
2. **Random histories.** Run `scripts/parity.py` with seeds 1 to 500 and at
   least 12 rounds. `docs/STATUS.md` says seeds above 200 and remote roots are
   untested; cover both.
3. **Shadow runs.** Use `scripts/shadow.py` on copies of realistic trees: both
   engines run on separate copies, and the resulting trees must be identical.
4. **Open defects.** Reproduce each item under "Open defects" in
   `docs/STATUS.md` as a failing test, fix it, or record why it stands.
5. **Faults.** Kill each engine mid-transfer, then run again; compare what the
   second run decides and confirm no user file is lost or half-written.

## 8. Rules for the agent

- No expected output is written by hand. If the reference cannot produce it,
  the case does not exist yet.
- Do not add an entry to `MISMATCHES.json` or a row to CONTRACTS section 8 to
  turn a red case green, except under a decision in section 4.
- Do not weaken, skip or delete a test to pass a gate. Report unrelated
  failures as they are.
- Compare whole outputs written to files. Do not judge a result through
  `grep` or `tail`; a filter can remove the one line that differs.
- Check every count: the number of cases recorded against the number of
  inputs written, and the number of tests run against the number defined.
- Pass absolute paths to child processes.
- Keep commits focused, one unit or one fix each, with imperative subjects.
- Use only disposable replicas and an isolated `UNISON` directory.
- If Docker, an OCaml toolchain or loopback SSH is unavailable, record it,
  carry on with everything that does not need it, and list it as unproven in
  the final report. Do not call that part compatible.

## 9. Final report

State: cases recorded, cases matching, tests run and passing,
random seeds covered, each remaining difference with its decision number, each
thing not proven and why. Update `docs/STATUS.md`, `docs/CONTRACTS.md`,
`docs/PORT_MAP.md` and `test/parity/MISMATCHES.md` to match.

## 10. Limits of this method

It proves the port matches the recorded cases and nothing more. It does not
cover inputs nobody recorded, timing and concurrency beyond the fault cases,
filesystems other than those tested, macOS, or interoperation with an upstream
server.
