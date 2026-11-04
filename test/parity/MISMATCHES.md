# Parity mismatch history

[MISMATCHES.json](MISMATCHES.json) is the machine-readable ledger used by
`scripts/parity.py`. `expected_failures` lists exact package/test names and
contract IDs; `resolved` preserves the five historical findings below.
Resolved entries are not allowed failures. Raw failing tests stay FAIL in reports;
the runner gate passes only when the observed failures exactly match the active list.

Recorded verbatim on 2026-10-16 during corpus extension work. Each entry:
scenario (subtest of `TestCorpus`), the contract rule suspected, and the
divergent outputs. These subtests failed at that time and documented real
behavioural gaps in the Go port — do not weaken them to pass.

## noupdate-b — C-REC-19 (recon.ml:341-343)

`-noupdate @B` must cancel **updates and deletions** propagating into
root B (recon.ml `shouldCancel`: the `DELETION` case tests `` `UPDATE ``
first). The port's `shouldCancel` (internal/recon/recon.go:487-490)
checks only `NoDeletion` for deletions, so the delete slips through.

Step 1 ("update+delete on a both blocked by noupdate @B"):

    decisions differ
    ref: [<-?-> f <-?-> g]
    go:  [----> g <-?-> f]

    ref out (relevant lines):
        changed  <=?=>            f
        deleted  <=?=>            g
        0 items will be synced, 2 skipped
          skipped: f (would update a file with noupdate or noupdatepartial set)
          skipped: g (would update a file with noupdate or noupdatepartial set)
    go out (relevant lines):
        file      <-?->            f
        deleted   ---->            g
        1 items will be synced, 1 skipped

    trees differ
    ref b = map[f:F|644|v1  g:F|644|g1  keep:F|644|k]   # g survives
    go  b = map[f:F|644|v1  keep:F|644|k]               # g deleted

## dontchmod-requires-perms0 — C-META-1 (props.ml validatePrefs, ~line 208)

Reference: `-dontchmod` with `perms != 0` is a fatal error
("If the 'dontchmod' preference is set, the 'perms' preference should be 0").
The port performs the props propagation (minus the chmod) instead.

Step 1 ("dontchmod alone is fatal"):

    exit mismatch ref=3 go=0

    ref out:
        Unison 2.53.8 (ocaml 4.14.1): Contacting server...

        Error: If the 'dontchmod' preference is set, the 'perms' preference should be 0

    go out:
        Reconciling changes
        props     ---->            f

        1 items will be synced, 0 skipped
        Propagating updates
        Saving synchronizer state
        Synchronization complete at 14:33:49  (1 items transferred, 0 skipped, 0 failed)

(Trees identical — ref aborted before any change; go's SetProps skipped
the chmod. Exit code and decision listing diverge.)

## links-false-ignored — C-DET-7 (fileinfo.ml:122-129 shouldIgnore)

Reference `-links=false`: the scan raises "path … is a symbolic link",
which `Fileinfo.shouldIgnore` swallows — the symlink is silently ignored,
other items sync, exit 0. The port rejects the flag at Load
(internal/session/session.go:143-145) → exit 3, nothing synced.

Step 0 ("symlink ignored under links=false"):

    exit mismatch ref=0 go=3

    ref out (relevant lines):
        Reconciling changes
        file     ---->            f
        1 items will be synced, 0 skipped
        Synchronization complete at 14:33:48  (1 items transferred, 0 skipped, 0 failed)
        # l never synced, no error shown

    go out:
        unison: links=false (symlink disabling) is not yet supported

    trees differ
    ref b = map[f:F|644|t]
    go  b = map[]

## follow-symlink — C-DET-7 (fileinfo.ml:99-114 statFn/Path.followLink)

`-follow "Name l"` dereferences the symlink at scan time: `l` is treated
as its target (a regular file) and propagated as file content. The port
parses `follow` into `Settings.Follow` but never wires it into
`scan.Options`, so `l` is synced as a symlink.

Step 0 ("followed link propagates its target as a file"):

    trees differ
    ref b = map[f:F|644|t  l:F|644|t\n  n:F|644|n]   # l is a real file
    go  b = map[f:F|644|t  l:L|777|f    n:F|644|n]   # l stays a symlink

(Decision lines agree — both print `----> l`; only the resulting type
diverges.)

## copyonconflict-prefer — C-XFER-3 (files.ml:90-117 prepareCopy/finishCopy)

With `-copyonconflict`, the loser of an overridden conflict keeps a copy
at `<path> (conflict_on_YYYY-MM-DD)`. The port has no copyonconflict
handling (not in prop.Options; prof.Copyonconflict unused).

Step 1 ("prefer @B leaves conflict copy on loser"):

    trees differ
    ref a = map[f:F|644|b2  f (conflict_on_2026-10-16):F|644|a2  keep:F|644|k]
    go  a = map[f:F|644|b2  keep:F|644|k]

(Exit code 0 and decision lines agree — `<---- f` under `-prefer @B`;
only the backup copy file is missing on the go side.)

---

## RESOLVED 2026-10-16

All five divergences were fixed in implementation (not weakened):

- **noupdate-b** — shouldCancel now tests noupdate for deletions first
  (recon.ml:341 ordering). Fixed in internal/recon/recon.go.
- **dontchmod-requires-perms0** — validatePrefs parity: dontchmod with
  perms!=0 is a fatal load error (props.ml:208). session.Load.
- **links-false-ignored** — symlinks silently skipped and archive
  preserved under links=false (fileinfo.ml shouldIgnore). scan.go +
  detect.go inScope.
- **follow-symlink** — follow matcher wired into scan.Options;
  lstat→stat of target; rsync fast path uses -L since CopyFile only
  sees File-typed sources. scan.go, session.go, prop.go.
- **copyonconflict-prefer** — files.ml finishCopy: on conflict-resolved
  items the loser's content is preserved as `name (conflict_on_DATE)`
  (` #N` collision suffix, `_was_deleted` marker when absent, original
  perms kept). session.go preserveConflict.

## Fresh baseline (2026-11-04)

The [retained clean-main evidence](baselines/2026-11-04/README.md) covers all
1,670 leaf tests successfully across two shards. The initial 25-minute runner
invocation timed out; its raw failure is retained, not allow-listed. The JSON
ledger distinguishes that incomplete invocation from complete corpus coverage.
New random/fault probes are outside this baseline and their failures remain red.
