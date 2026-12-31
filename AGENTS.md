# Repository Guidelines

## Mission

Build an independent file synchronizer with a user-friendly command interface
and Pkl as its native configuration format. The future `cmd/<new-name>/main.go`
owns the native interface. Keep `cmd/unison/main.go` as the compatibility entry
point, with the public interface of upstream Unison v2.53.8 as its contract.
Track compatibility gaps against that reference and verify behavior with the
upstream executable.

Both entry points share the sync engine and its internal configuration model.
Translate Unison `.prf` profiles into that model at the compatibility boundary
and provide a migration command that writes native Pkl profiles.

## Project Structure & Module Organization

This Go project started as a port of Unison v2.53.8.
`cmd/unison/` contains the compatibility executable. `internal/` separates CLI parsing,
preferences, scanning, reconciliation, propagation, replica transport, archive
state, sessions, and watchers. Unit and regression tests sit beside source in
`*_test.go`; `test/parity/` compares the port with upstream Unison. `pkl/Unison.pkl`
defines profile configuration; `internal/prefs/*.pkl.go` contains generated types
(`mise run gen` regenerates them).
`docs/CONTRACTS.md` records behavior and intentional differences. `scripts/parity.py`
runs comparisons and writes evidence under `parity-results/`.

### Where shared capabilities live

Use these instead of writing another copy:

- Shell quoting, upstream `Util.splitIntoWords`, process-group commands → `internal/shell`
- State directory, canonical host name → `core.StateDir`, `core.CanonicalHostName`
- Property comparison and stripping (props.ml rules) → `core.PropsSync`
- Case folding, composition, path order → `core.CaseMode`, `core.Compare`, `core.SortPaths`
- Parent/subtree paths, transfer-temp names → `core.Parent`, `core.Under`, `core.IsTempName`
- Copy/delete/setprops classification and source/destination sides → `core.ReconItem.Action`, `Sides`
- Local vs remote replica → `replica.IsLocal`
- Archive metadata and the ops audit → `internal/state` methods (no raw SQL elsewhere)
- Archive location → `session.ArchiveNames`, `session.LocateArchive`
- Preference names, kinds, aliases, booleans, tri-states → `internal/prefs` registry
- Pkl string literals → `prefs` `pklString`
- Extended attributes (list/get/set/copy) → `internal/xattr`
- Terminal input, tty detection, ANSI styling → `internal/terminal`
- Parity script glue (git/binary info, reports, docker runs) → `scripts/common.py`

## Build, Test, and Development Commands

The module declares Go 1.26.0 in `go.mod`; local development with mise uses
Go 1.27.4 and Pkl 0.33.1 as pinned in `mise.toml`.

- `mise run build` builds `bin/unison-go` and `bin/prf-to-pkl` with the mise toolchain.
- `mise run check` runs every lint and format check; `mise run fix` applies fixes.
- `go build ./cmd/unison` builds `./unison`.
- `go run ./cmd/unison -help` displays local CLI usage.
- `go test ./internal/... ./cmd/...` runs unit and session tests.
- `go test -race ./internal/... ./cmd/...` checks those tests for data races.
- `go vet ./...` checks Go code for suspicious constructs.
- `python3 scripts/parity.py` builds both engines and runs parity checks in
  Docker; requires Python 3, Git, Docker, and network access for the initial build.
- `uv run python -m unittest discover -s scripts -p 'test_*.py'` tests the scripts;
  `pyproject.toml`/`uv.lock` hold their Python dependencies.

See `docs/DEVELOPMENT.md` for local parity prerequisites and reference-binary setup.
`README.md` is for users of the program.

## Coding Style & Naming Conventions

Format changed Go files with `gofmt` (tab indentation). Use lowercase package
names, exported `MixedCaps` identifiers, and descriptive test filenames such as
`transfer_verification_test.go`. Extend the package responsible for the behavior.
Preserve error handling and filesystem safety checks. Update the Pkl schema and
regenerate bindings rather than hand-editing generated files.

## Testing Guidelines

Use Go's `testing` package with `TestXxx` functions and isolated `t.TempDir()`
replicas/state. Add regression tests for behavior changes; add reference scenarios
for compatibility changes. No numeric coverage threshold is defined. Report
skipped checks and parity limits explicitly; skips do not establish compatibility.
Use disposable replicas and an isolated `UNISON` directory for manual sync tests.

## Commit & Pull Request Guidelines

History uses imperative subjects, including `feat:` and `chore:` prefixes; follow
the style appropriate to the change. Keep commits focused. PR descriptions should
explain the problem, resulting behavior, validation commands/results, and any
compatibility limits; link relevant issues. Update contracts when behavior changes.

## Agent-Specific Instructions

Plans and tasks must not depend on GitHub Actions or human intervention to proceed.
Run required validation locally and record any unavailable prerequisites.

For authorized tickets, use focused local tests and reproducible parity checks.
Do not ask for routine confirmation to continue; merge when authorized and the
relevant local checks pass. Report unrelated failures without hiding or weakening
them. If development or required verification needs a separate sandbox, stop and
explain what the user needs to provision before continuing that work.

## CodeGraph

When a `.codegraph/` directory exists at the repository root, use
`codegraph_explore` or `codegraph explore` before grep/find or reading files to
understand or locate code. Otherwise, skip CodeGraph; indexing is the user's
decision.
