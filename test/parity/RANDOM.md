# Random differential histories

`TestRandomHistories` runs seeds 1, 2 and 3, twelve sync rounds each, through
`Run` on every normal parity invocation. Each round edits both replicas, with
create/edit/delete/rename/chmod/symlink/directory replacement operations. The
Each history finishes with an explicitly authorized `force @A` recovery round
and the shared convergence, byte-preservation and idle-restart invariants. Random
conflict/ignore/noupdate rounds do not falsely require convergence.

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
with `go test ./test/parity -run '^TestRandomHistories$' -count=1` (set the normal
binary environment variables). Add confirmed minimized histories to the fixed
corpus, with their contract IDs; do not automatically allow-list random failures.

The shrinker only accepts exit/decision/tree mismatches, never fixture errors or
timeouts. It finds a deletion-minimal round history followed by a group reduction,
not a globally minimal operation sequence or preference set. It does not alter
individual operations because that could invalidate rename/chmod preconditions.

## Initial finding: enabling times after a copy (C-META-2)

The default seeds found a real divergence when `times` changes from false to
true on existing archives. Seed 2 shrank to copying a mode-0600 file from B to A
with a historical mtime, then enabling `times=true`. Upstream reports a property
conflict; the port chooses propagation instead. The regression is promoted to
`TestRandomRegressionTimesAfterCopy`; it and the random failures stay red.
No seeds were removed or allow-listed. This PR remains draft until the mismatch
is understood/fixed, rather than making the normal per-commit gate knowingly red.
