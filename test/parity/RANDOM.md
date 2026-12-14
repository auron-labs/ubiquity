# Random differential histories

`TestRandomHistories` runs seeds 1, 2 and 3, twelve sync rounds each, through
the local-lane scenario runner on every normal parity invocation.
`TestRandomHistoriesSSH` runs the same histories with replica b reached through
each engine's own server over loopback SSH, and skips when that is unavailable.
Seed, round, replay and shrinking controls are shared by both. Each round
edits both replicas, with create/edit/delete/rename/chmod/symlink/directory
replacement operations. Each history finishes with an explicitly authorized
`force @A` recovery round and the shared convergence, byte-preservation and
idle-restart invariants. Random conflict/ignore/noupdate rounds do not falsely
require convergence.

The small shared name pool deliberately creates conflicts, Unicode normalization
variants and case collisions. Preferences vary by round (prefer, ignore,
fastcheck, times, noupdate). This samples combinations, not exhaustive coverage.

Run more seeds locally or nightly without depending on CI:

```sh
python3 scripts/parity.py --random-seeds "$(seq -s, 1 1000)" --random-rounds 50 --timeout 24h
```

Seeds and round count appear in report.json's environment. Failing test output
is retained in events.jsonl and report.md. A failing history is replayed in fresh
processes, reduced by removing whole rounds and independent operation groups,
and printed as JSON. Save that JSON and use `UNISON_RANDOM_REPLAY=/absolute/file`
with `go test ./test/parity -run '^TestRandomHistories$' -count=1`, or
`'^TestRandomHistoriesSSH$'` for an SSH failure (set the normal binary
environment variables). Add confirmed minimized histories to the fixed
corpus, with their contract IDs; do not automatically allow-list random failures.

The shrinker only accepts exit/decision/tree mismatches, never fixture errors or
timeouts. It finds a deletion-minimal round history followed by a group reduction,
not a globally minimal operation sequence or preference set. It does not alter
individual operations because that could invalidate rename/chmod preconditions.

## Initial finding: enabling times after a copy (C-META-2)

The default seeds found a real divergence when `times` changes from false to
true on existing archives. Seed 2 shrank to copying a mode-0600 file from B to A
with a historical mtime, then enabling `times=true`. Upstream reports a property
conflict; the port chose propagation instead. This is fixed: the engine now
records whether each modification time was synchronized (SQLite schema 5,
protocol 0.12.0; see C-META-2). The regressions that pin it are
`TestRandomRegressionTimesAfterCopy`, `TestTimesToggleScenarios` and
`TestSSHTimesToggleScenarios`. No seeds were removed or allow-listed.

## Finding: ignored children and `confirmbigdel` (C-REC-20)

At 20 rounds, seed 61 hides everything that remains in one replica with an
ignore rule. The port aborted with "The root of one of the replicas has been
completely emptied" (exit 3 in batch mode) where upstream synchronizes
normally, because upstream counts entries on disk before applying ignores
(`update.ml:1964-1966`). This is fixed (protocol 0.13.0; see C-REC-20). The
regressions that pin it are `TestConfirmBigDelIgnoredEntries`,
`TestConfirmBigDelRequestedPaths` and their SSH twins.

On `623d035`, seeds 1 to 200 at 20 rounds pass in both lanes
(`parity-results/random-local-200x20-20261214T230447Z/` and
`parity-results/random-ssh-200x20-20261214T225136Z/`). Higher seeds have not
been run.
