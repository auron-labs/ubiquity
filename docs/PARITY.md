# Parity

Rule-to-test mapping, executed results, and evidence. Reference: Unison v2.53.8
(`36bdb88f`, `.ref/unison-src`). Port binary: `unison` built from this repo.

## Harness

`test/parity/`: one scenario corpus (`corpus_test.go`), two runners in
`harness.go`. Each scenario builds independent trees for ref and Go
binaries, applies identical edits, runs both with `-batch -ui text
-dumbtty`, then compares: exit codes (exact), reconcile decision lines
(normalized to `<arrow> <last-token>`; `=`→`-` in arrows; corpus paths
may not contain spaces), and resulting trees
(`type|mode|content/target` per path). `@A`/`@B` flag tokens expand to
the per-binary root path. Missing reference binary FAILS (no skips).

## Results

`go test ./test/parity/ -run TestCorpus` — 2026-10-16, all PASS
(13/13). Compared exit code + decision arrows + final trees for both
binaries on every step.

| Contract ID | Test | Result |
|---|---|---|
| C-DET-2, C-REC-1/2, C-PROP-1 | create-one-file (2 steps incl. no-op) | PASS |
| C-DET-4, C-REC-1 | update-b→a | PASS |
| C-REC-13, C-CLI-5 | conflict-both-edited (exit 1) | PASS |
| C-REC-9 | identical-both-edited | PASS |
| C-PROP-5 | delete-with-survivor | PASS |
| C-REC-20 | empty-root-abort (exit 3 batch) | PASS |
| C-REC-16 | delete-vs-modify (exit 1) | PASS |
| C-PROP-3 | subdir-tree | PASS |
| C-DET-7 | symlink | PASS |
| C-REC-18 | prefer-newer (`<====` arrow observed both sides) | PASS |
| C-DET-9, C-PAT-1/2 | ignore-pattern (`Name *.log`) | PASS |
| C-DET-6, C-META-1 | props-only-change (chmod) | PASS |
| C-REC-17 | force-direction (`-force @A`) | PASS |

## Preference inventory (v2.53.8, extracted from source)

86 user prefs + 6 CLI-only + pseudo prefs — see CONTRACTS.md §10 and
`pkl/Unison.pkl` (every user-facing pref is in the schema; aliases and
removed prefs handled in `internal/cli/flagdefs.go`).

## Known intentional differences (pending user approval)

- Profile/config files are Pkl (`.pkl`), not `.prf`. Flag spellings preserved.
- Archive is one SQLite DB per profile (WAL), not marshalled `ar*` files.
- Content fingerprint is SHA-256, not MD5 (archive-internal; not observable).
- New statistics output (SQLite-backed) has no reference equivalent.
- Socket listener UI ("Unison server" accept loop) replaced by SSH-spawned
  server mode only.
