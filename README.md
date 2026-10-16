# unison-rs

A Go port of Unison's CLI, daemon, local synchronization and SSH
synchronization (reference: Unison v2.53.8, pinned at `.ref/unison-src`).
See `plan.md` for scope and `docs/` for the behavioral contract,
status, and parity evidence.

## Build & test

```sh
go build ./cmd/unison          # produces ./unison
go test ./...                  # unit + session tests
go test ./test/parity/         # dual-binary parity vs reference Unison
```

The parity suite requires the reference binary; build it once:

```sh
cd .ref/unison-src && make     # needs ocaml; produces src/unison
```

## Configuration

Profiles are Pkl files at `$UNISON/<name>.pkl` (`$UNISON` defaults to
`~/.unison`) that amend `pkl/Unison.pkl`:

```pkl
amends ".../pkl/Unison.pkl"

roots = new Listing { "/path/a" "ssh://host/path/b" }
times = true
ignore = new Listing { "Name *.log" }
```

All Unison preference spellings work as single-dash flags
(`-batch`, `-times`, `-ignore "Name *.tmp"`, `-prefer newer`, …).
Removed prefs error out; aliases are accepted. See `docs/CONTRACTS.md`
for the `.prf` → Pkl mapping and intentional differences.

## Layout

- `cmd/unison` — entry point (`-server` mode for SSH remotes)
- `internal/cli` — pflag compat layer (single-dash Unison flags)
- `internal/prefs` — generated Pkl types + loader (`pkl` executable required)
- `internal/scan` — traversal, metadata, fastcheck, update detection
- `internal/pred` — PATHSPEC pattern matching (Name/Path/BelowPath/Regex)
- `internal/recon` — reconciliation matrix + prefer/force overrides
- `internal/prop` — propagation: rsync/copy → temp → verify → rename
- `internal/state` — SQLite archive + stats (WAL, per-replica rows)
- `internal/session` — orchestration, confirmbigdel, exit codes
- `internal/server` — `-server` mode for SSH remote ends
- `test/parity` — shared scenario corpus run against both binaries
