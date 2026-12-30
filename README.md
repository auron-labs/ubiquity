# unison-rs

A Go port of Unison's CLI, daemon, local synchronization and SSH
synchronization (reference: Unison v2.53.8, pinned at `.ref/unison-src`).
See `docs/plan.md` for scope and `docs/` for the behavioral contract,
status, and parity evidence.

## Build & test

```sh
go build ./cmd/unison          # produces ./unison
go test ./internal/... ./cmd/... # unit + session tests
go test ./test/parity/         # dual-binary parity vs reference Unison
```

If you use mise for local development, `mise.toml` pins Go 1.27.4 and Pkl
0.33.1, and `mise run build` builds `bin/unison-go`. This is separate from the
test toolchain: the CI unit job reads the Go version from `go.mod`, and the
parity image pins Go 1.26.0. Both pin Pkl 0.32.1.

`go test ./internal/... ./cmd/...` needs three things on a development host:

- a `pkl` executable on `PATH`;
- `umask 022`, which some fixtures assume;
- either no `watchman` on `PATH` or a usable one. watchman-rs needs
  `WATCHMAN_SOCK` set to its daemon's socket, otherwise the Watchman tests time
  out.

`TestSSHSync` skips without passwordless loopback SSH.

The parity suite requires the reference binary; build it once:

```sh
git clone --depth 1 --branch v2.53.8 https://github.com/bcpierce00/unison.git .ref/unison-src
make -C .ref/unison-src tui    # needs ocaml; produces .ref/unison-src/src/unison
```

To build both engines and run the comparison in a disposable Linux container:

```sh
python3 scripts/parity.py      # requires Python 3, Git and Docker
```

To also qualify the optional Watchman backend against an existing
[`watchman-rs`](https://github.com/auron-labs/watchman-rs) checkout:

```sh
python3 scripts/parity.py --watchman-src ../watchman-rs
```

This builds the supplied source with locked Cargo dependencies (Rust 1.99.0)
in a separate Docker build stage, then runs its daemon in isolated temporary
runtime directories. The report records the source revision, dirty status and
tested image ID. The three additional required checks cover directory/link
events, event-driven CLI synchronization compared with upstream polling, and
mmap changes recovered by periodic safety scans. Missing, failed or skipped
Watchman checks make a requested run incomplete; the default run does not
claim this optional coverage. Source is supplied locally so private repository
credentials never enter the build. `--local --watchman-src ...` uses Cargo on
the host instead, in addition to the local prerequisites below.

For normal use with watchman-rs, put its built `watchman` executable on `PATH`
and export `WATCHMAN_SOCK` to its running daemon's absolute socket path.
The backend still invokes `watch-project` through that CLI, but streams JSON
subscriptions directly to the selected socket: watchman-rs's persistent CLI
currently buffers stdin/output. Without `WATCHMAN_SOCK`, the existing
`watchman -j -p` subscription path is unchanged.

The image builds [upstream v2.53.8](https://github.com/bcpierce00/unison/tree/v2.53.8)
and this checkout, and runs as an unprivileged user with real loopback SSH.
The first build needs network access; test execution has networking disabled
except for loopback. No host replicas or SSH configuration are mounted.
The cached image layers speed up later runs. The suite timeout defaults to 60m;
use `--timeout 90m` (positive integer plus s/m/h) on slower hosts. Timeout or
interruption remains an incomplete failure, never an expected mismatch.

Each run saves `report.md`, `report.json`, raw `events.jsonl`, and `runner.log`
under a new `parity-results/run-*` directory. The report lists passing, failing,
and skipped checks, with exact exit, decision, and tree differences for failures.
Exit status is 0 when execution is complete and failures exactly match
[`test/parity/MISMATCHES.json`](test/parity/MISMATCHES.json), 1 for new failures
or stale expected failures (including unexpected passes), and 2 for incomplete
execution (including skipped SSH checks). Each expected failure names its exact
Go package, leaf test and contract ID from `docs/CONTRACTS.md`; missing expected
tests also fail the gate. Remove an entry when its gap is fixed. Expected failures
retain FAIL status, counts and diagnostics; gate PASS does not claim full parity. Build/setup failures also
produce a report; see `runner.log` for their diagnostics.

[Seeded random histories](test/parity/RANDOM.md) run by default; use
`--random-seeds`, `--random-rounds` and `--timeout` for larger reproducible runs.

The suite includes the local/SSH corpus, explicit inputs for all 102 config fields,
upstream-derived regression cases, repeat/daemon checks, and all 36 pairs of six
post-sync states for one path, followed by another sync to check archive history.
The inventory guard fails when a profile field has no test input. See
[upstream testing and coverage limits](test/parity/UPSTREAM.md) for the source
mapping and the difference between an option probe and full behavioral coverage.
This establishes parity within that corpus and bounded model. It does not
establish universal equivalence, wire/archive compatibility, fault recovery,
or parity on other filesystems/platforms. Timestamps are compared only for
explicitly selected paths. Intentional differences remain in
`docs/CONTRACTS.md`.

### Whole-app oracle replay

`test/go-anything/inputs.jsonl` defines a whole-program corpus recorded from
the pinned upstream executable with
[go-anything](https://github.com/boracomet/go-anything). It covers parser
acceptance for every option upstream `-help` prints, argument and profile
errors, local batch synchronizations, and interactive prompt, help and EOF
handling. Build the port and replay it:

```sh
go build -o bin/unison-go ./cmd/unison
go-anything app replay . -- scripts/go-anything/unison-case bin/unison-go
```

Run the replay with `pkl` on `PATH` (for example, inside `mise exec --`).
`scripts/go-anything/record` re-records the corpus from `.ref/unison-ref`.
Outputs are compared byte for byte apart from timestamps, durations and the
version string. Where the port intentionally differs (its native `-help`
listing and Pkl-first profile lookup), those cases wildcard the differing
output and still check exit status and diagnostics. The corpus complements the
differential parity suite above; it does not replace it.

For a Linux sandbox or an existing local toolchain, install Go from `go.mod`,
Pkl, uv, tui-test, rsync, ACL tools (`setfacl`), and upstream Unison, then use:

```sh
python3 scripts/parity.py --local --ref-bin /absolute/path/to/upstream/unison
uv run python -m unittest discover -s scripts -p 'test_*.py'  # script self-checks
```

The local runner records the actual reference version, so a distribution's
different Unison version is visible. SSH checks need passwordless
`ssh -o BatchMode=yes localhost true`; otherwise the run is incomplete.
Group fixtures require a supplementary group distinct from your primary group.
Ownership checks also require passwordless SSH to a distinct user named
`replica` on localhost. The Docker runner supplies both users and all tools.
Use `--output /path/to/new-directory` to choose where reports are saved.

## Production qualification

See [the qualification runbook](docs/PRODUCTION_QUALIFICATION.md) for isolated
shadow comparisons, read-only canary checks, disposable watch soak and scale
probes. These tools do not certify a release or automatically migrate live pairs.

## Configuration

Native profiles are Pkl files at `$UNISON/<name>.pkl` (`$UNISON` defaults to
`~/.unison`). They amend `pkl/Unison.pkl`.

```pkl
amends ".../pkl/Unison.pkl"

roots = new Listing { "/path/a" "ssh://host/path/b" }
times = true
ignore = new Listing { "Name *.log" }
```

All Unison preference spellings work as single-dash flags
(`-batch`, `-times`, `-ignore "Name *.tmp"`, `-prefer newer`, …).
Removed prefs error out, and aliases are accepted.

The `unison` command also reads Unison `.prf` profiles directly, without
running Pkl. Use the full filename to choose a format explicitly. Given a
profile name, it looks for an exact filename first, then `<name>.pkl` and
`<name>.prf`. If neither default profile
exists, it creates `default.pkl` with private permissions and a sibling schema
file. Command-line options apply to the current run.

To migrate a profile, run this from the checkout with `pkl` on `PATH`.

```sh
go run ./cmd/prf-to-pkl ~/.unison/work.prf ~/.unison/work.pkl
```

The converter resolves `source` and `include` from the input directory,
expands them into the output, and validates the result against the native
schema. It requires a new output filename. Keep the generated schema beside
the Pkl profile if you move it. See the [profile mapping](docs/CONTRACTS.md#9-prf--pkl-mapping)
for details.

`ssh://host/path` is relative to the home directory on the host and
`ssh://host//path` is absolute, as in upstream Unison. The host must have this
program installed: both ends speak its own protocol, not upstream's. Without
`-servercmd` the host is asked for the command name this program was run as
(for example `unison-go`), which must be on the `PATH` of its login shell.

`-servercmd` accepts remote command text, for example
`-servercmd "env MY_VAR=value /usr/local/bin/unison-go"`. Quote a remote path
containing spaces inside that text, such as
`-servercmd "'/opt/My Unison/unison-go'"`. The remote shell interprets those
quotes after Unison's space/backslash argument splitting. Both Go SSH peers
must use protocol 0.15.0.

The text UI shows each replica's change on its side of the direction arrow.
For example, `<---- new file` means the file was created on replica 2 and is
set to copy to replica 1.

In the text UI, `I`, `N`, and `E` permanently ignore the current path, basename,
or extension. In Pkl profiles, rules go in the managed `interactiveIgnore`
listing. In PRF profiles, rules are appended as `ignore =` lines. Remove an
entry and restart to unignore it. `-addprefsto` selects another destination
profile.

## Error reporting

Set `SENTRY_DSN` to send crashes of the `unison` executable (client or
`-server` end) to Sentry. Without it nothing is reported.

## Layout

- `cmd/unison` — compatibility entry point (`-server` mode for SSH remotes)
- `cmd/prf-to-pkl` — profile migration command
- `internal/cli` — command-line parser following upstream uarg.ml (single-dash Unison flags)
- `internal/prefs` — profile model, preference registry, PRF/Pkl loaders (`pkl` executable required for Pkl)
- `internal/core` — sync model (props, recon items, case modes, path order), host environment
- `internal/scan` — traversal, metadata, fastcheck, update detection
- `internal/pred` — PATHSPEC pattern matching (Name/Path/BelowPath/Regex)
- `internal/recon` — reconciliation matrix, moves, prefer/force overrides
- `internal/replica` — replica targets: local filesystem and the SSH wire protocol
- `internal/server` — `-server` mode for SSH remote ends
- `internal/prop` — propagation: rsync/copy → temp → verify → rename
- `internal/xattr` — extended-attribute policy, read/apply/copy
- `internal/state` — SQLite archive, metadata, ops audit, locks
- `internal/session` — one sync run: settings, plan, propagate, text UI
- `internal/terminal` — tty input, signals, colour
- `internal/shell` — upstream word splitting, quoting, external commands
- `internal/selftest` — `-selftest` scenarios and runner (shared with `test/parity`)
- `internal/daemon`, `internal/watch` — repeat mode and filesystem watchers
- `internal/trace` — log file and debug output
- `test/parity` — shared scenario corpus run against both binaries

## Upstream attribution

Upstream-derived tests and the translated regex engine retain
GPL-3.0-or-later notices; see [LICENSE.upstream](LICENSE.upstream).
