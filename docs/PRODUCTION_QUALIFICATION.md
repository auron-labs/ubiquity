# Production qualification: shadow, canary, soak and scale

A PASS from these tools is evidence for that input/run, **not** a production
safety guarantee. The port and upstream have incompatible wire and archive
formats. Migrate a whole replica pair; never connect different engines.

## Shadow (read-only inputs, disposable copies)

Pause writers and take read-only, point-in-time snapshots of **both** replicas
with your filesystem's btrfs/ZFS snapshot tools. A reflink copy by itself is not
an atomic snapshot of an actively changing directory. Keep sources quiescent
throughout this run. Do not point the tool at live production roots.

```sh
python3 scripts/shadow.py /snapshots/a /snapshots/b --quiescent-snapshots \
  --ref-bin /absolute/unison-ref --port-bin /absolute/unison-go \
  --output /reflink-filesystem/shadow-evidence \
  --ignore 'Name *.cache' --ignore 'Path private'
```

Python 3.11+, GNU `cp`, both engines and their normal runtime prerequisites
(including Pkl on PATH) are required. Each engine gets distinct `cp -a
--reflink=always` copies and an empty isolated archive/HOME. No hardlinks to
inputs, no shell commands/profiles from the production pair, no live sync.
Copy failure (including a filesystem without reflinks) fails closed. Sources
are checksum-verified before and after. The evidence directory must be new,
outside both roots, and is created private (0700). It retains copies and logs:
**treat it as production-sensitive data**, and remove it securely afterward.

The report compares exits, normalized decisions, and both resulting trees
(SHA-256 bytes, types, permission bits and symlink targets; `--times` adds file
mtimes). Successful runs must also be idle and tree-stable on a second sync.
Exit 1 conflicts can be differentially equivalent, not converged. This does not
compare xattrs/ACLs, ownership, sparse extents or hardlink topology. Only explicit
ignore patterns and `times` are supported here; translate production rules
explicitly rather than importing a profile that could point to live roots,
execute hooks, or write to external backup paths. Unsupported preferences are
not silently claimed as covered.

## Canary (operator-controlled, no automated live writes)

1. Choose one low-risk pair, stop scheduled upstream jobs and writers, and take
   restorable snapshots of **both roots and the upstream archive on each host**.
   Verify restoration on disposable copies. Keep those snapshots immutable.
2. Record pre-run manifests with the command below. Create a **new**, port-only
   archive directory; never point the port at an upstream state directory.
3. Run the port with backups enabled (`-backup 'Name *'`, a separate central
   `-backupdir`, and enough free space). Do not disable deletion confirmations
   on a live pair. Review conflicts/directions before authorizing propagation.
4. With writers still paused, record after manifests and a backup manifest,
   then run the read-only check. Declare exact deliberately discarded paths;
   never infer authorization from the port's own proposed direction.
5. Run the same sync again and require zero decisions/changes; record manifests
   again and compare to the first after-manifests. `canary-check` alone cannot
   establish idempotence from only one pair of snapshots. Resume writers only
   after reviewing the evidence. Repeat these checks after each canary run.

```sh
python3 scripts/qualification.py manifest ROOT_A --output before-a.json
# Likewise before-b.json; after sync, after-a.json, after-b.json, backups.json.
python3 scripts/qualification.py canary-check \
  --before-a before-a.json --before-b before-b.json \
  --after-a after-a.json --after-b after-b.json --backups backups.json \
  --discard explicitly-approved-path --ignore exact-ignored-subtree
```

Manifests contain filenames and hashes, not file bytes, but are still sensitive.
The check requires equal trees outside explicit ignored paths, backup evidence
or deliberate authorization for overwritten/deleted regular-file bytes, and no
new transfer temps. It does not prove historical backup completeness. Local
backup patterns and preference-driven permission asymmetry need separate checks;
do not waive unexplained errors to get a green result.

**Rollback:** stop the port, preserve its evidence/backups, restore both roots
and the upstream archive from the same pre-canary point, or cold-initialize a
new upstream archive against the current roots and review every direction.
Keeping an old upstream archive alone is not a safe rollback of changed roots.
Never convert or reuse the port archive as if it were upstream-compatible.

## Disposable watch soak

On a provisioned Boat VM with enough lifetime and disk, run detached:

```sh
nohup setsid python3 scripts/qualification.py soak \
  --port-bin /absolute/unison-go --hours 24 --seed 42 \
  --output /home/user/soak-evidence > /home/user/soak.log 2>&1 < /dev/null &
```

Increase to 72 hours before release. It runs `-repeat watch` on disposable roots,
mutates both sides in disjoint namespaces, requires convergence to an independent
checksum oracle between batches, samples RSS and open FDs, and requires a final
idle restart. A dead watcher or failure to converge fails the run. It records
resource samples, not an arbitrary memory-growth PASS threshold: review trends.
This is not simultaneous conflicting writers, network-fault, or real-host soak
coverage. Short smoke runs do not substitute for 24–72 hours.

## Scale

```sh
python3 scripts/qualification.py scale --ref-bin /absolute/unison-ref \
  --port-bin /absolute/unison-go --output /home/user/scale-evidence
```

Defaults: 100,000 small files plus a 2 GiB file for each engine, followed by an
idle restart. Allow at least 10 GiB free (more for archives and filesystem
allocation). GNU `/usr/bin/time` records per-process peak RSS in KiB; wall time
covers only the sync process, not generation/hash checks. Both engines must
converge without losing bytes and produce the same trees. Retain binary versions,
commit IDs and machine/filesystem details alongside evidence. Run multiple times
with controlled cache state before attributing a timing difference to a code
regression; one noisy run is not a benchmark or performance release gate.

No production pair, snapshots, rollout or full-duration VM soak is supplied by
this repository. These tools intentionally do not provision VMs or perform
unsupervised canary writes.
