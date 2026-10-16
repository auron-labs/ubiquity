# Parity

Rule-to-test mapping, executed results, and evidence. Reference: Unison v2.53.8
(`36bdb88f`, `.ref/unison-src`). Port binary: `unison` built from this repo.

## Harness

`test/parity/` (planned): one scenario corpus, two runners (reference `unison`,
Go `unison`). Each scenario gives independent copies of the same starting trees,
equivalent `.prf`/Pkl preferences, scripted user responses, and a sequence of
edit/run steps. Compared: reconcile decisions, stdout/stderr (normalized), exit
codes, resulting file trees + metadata, and archive persistence across runs.
Every normalization applied must be listed in the scenario definition.
A missing reference binary or fixture FAILS the run (no silent skips).

## Results

| Contract ID | Test | Reference run | Go run | Result | Evidence |
|---|---|---|---|---|---|
| (none yet) | | | | | |

## Known intentional differences (pending user approval)

- Profile/config files are Pkl (`.pkl`), not `.prf`. Flag spellings preserved.
- Archive is one SQLite DB per profile (WAL), not marshalled `ar*` files.
- Content fingerprint is SHA-256, not MD5 (archive-internal; not observable).
- New statistics output (SQLite-backed) has no reference equivalent.
- Socket listener UI ("Unison server" accept loop) replaced by SSH-spawned
  server mode only.
