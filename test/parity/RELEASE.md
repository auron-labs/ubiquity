# Release qualification: filesystem and crash probes

This is **not** a release certificate. `release_matrix.py` runs the unchanged
corpus plus the release-only `qualification` build-tag probes, writes separate
raw events/reports for each mount, and uses the same known-failure gate. It
requires existing writable mounts; it never formats disks, mounts filesystems,
changes host networking, provisions VMs, or kills unrelated processes.

On a disposable, explicitly provisioned Boat VM, install Docker and the kernel
filesystem tools. Provision separate loop-backed ext4, xfs, btrfs and vfat mounts
and a bounded tmpfs. Give the image's `parity` user (UID 1000) write access. Keep
images outside the mounts, record `uname -a`, `findmnt`, mkfs versions, mount
options and image sizes with the evidence. Include ext4 both normally and with
casefold enabled on the test directory (`mkfs.ext4 -O casefold`, `chattr +F` on
an **empty** directory). The script checks the actual mount type, not casefold
attributes. Never use a production block device.

```sh
python3 scripts/release_matrix.py --output /home/user/release-evidence \
  --filesystem ext4=/mnt/ext4 --filesystem xfs=/mnt/xfs \
  --filesystem btrfs=/mnt/btrfs --filesystem vfat=/mnt/vfat \
  --filesystem tmpfs=/mnt/tmpfs --fault-seed 42
```

vfat/casefold legitimately cannot satisfy some Unix/case-sensitive corpus
contracts. Such failures stay red; do not put them into the ordinary overlayfs
ledger merely to make the release run green. Capacity must fit the corpus plus
32 MiB per crash probe. A tiny tmpfs is **not** a complete ENOSPC recovery test.

`TestQualificationCrashRecovery` waits for a real destination artifact, adds a
seeded millisecond delay, kills the isolated local client's process group with
SIGKILL, then starts a new process. Both engines must preserve all source bytes,
converge, remove staging artifacts and be idle on another restart. A missed
injection fails rather than claiming crash coverage. `-ignorelocks` is used
only on disposable archives after the crash. This is not a randomized scheduler
and does not cover remote server crashes or failures at every archive commit.

## Still required before release (not automated or established here)

* Place roots/subdirectories on different mounts; verify actual differing
  `st_dev` values before claiming cross-device move coverage. TMPDIR alone only
  relocates the whole fixture; it does not establish cross-device renames.
* Dedicated bounded-volume ENOSPC probes: preserve a pre-fault checksum manifest,
  exhaust space **after** initial archive creation, require a transfer failure,
  free space, restart and check bytes/backups/convergence/idleness.
* Two provisioned VMs with different users over real SSH; copy both engines to
  each VM. Test each engine against itself, never port against upstream. Inject
  server SIGKILL, drop only that test's SSH transport, and add latency/loss with
  `tc netem` in a dedicated network namespace, never the management interface.
  Verify that each fault actually occurred and retain client/server logs.
* Apply libfaketime to the **test processes only** for clock skew, not the VM
  clock or SSH daemon. Record skew, delay/loss parameters and seeds. Recovery
  must converge without silently authorizing lost file contents.

Repository instructions prohibit provisioning a separate sandbox automatically.
These remaining probes need separately provisioned disposable hosts and mounted
filesystems; no cross-host, ENOSPC, network-fault or filesystem-matrix pass is
claimed by a normal Docker run or by this tooling.

## Initial local fault finding (2026-11-04)

The release-only test was built in the pinned Docker environment and run with
seed 1. Upstream recovered; the port was killed during propagation but, after a
successful recovery exit, retained a file matching
`.unison.payload-00.*.unison.tmp`. The independent checker reported both a
leftover transfer temp and non-convergence. This failure is **not allow-listed**.
Reproduce without provisioning a VM:

```sh
docker build --build-arg PARITY_TAGS=qualification -t unison-release-parity \
  -f test/parity/Dockerfile .
docker run --rm --init --network=none -e UNISON_FAULT_SEED=1 \
  unison-release-parity '-test.run=^TestQualificationCrashRecovery$'
```

The probe still fails for the port and passes for the reference. After the
recovery run exits 0, the files have identical bytes and a further run is idle;
the leftover temp is the only difference, which the checker reports both as a
leftover and as non-convergence between the replicas. A red crash check is
useful evidence, not a filesystem or production qualification pass.

### Related recovery gaps

* Start-up cleanup (`TempCleanup` in `internal/replica/local.go`; the server's
  `tempCleanup` in `internal/server/server.go`) removes only regular files older
  than 30 days and never directories. A killed directory copy therefore leaves
  its staging directory permanently.
* `prop.CommitReplacement` (`internal/prop/replace.go`) moves the original
  destination aside under a temp name when the existing destination or its
  replacement is a directory. A kill between its two renames leaves the original
  only under that name. The next run reports a conflict, and if the original is
  a regular file older than 30 days, start-up cleanup deletes it. Upstream
  writes `DANGER.README` and refuses to start in that state (`files.ml`).
* The archive lock is held only while opening the archive and around each
  transaction (`Open` and `Tx` in `internal/state/archive.go`), not for the whole
  run, so two runs of one pair can overlap. Upstream locks for the whole run.

The probe kills a local file transfer only. A directory transfer, the
move-aside window, an SSH destination and later kill points are not exercised.
The fix design is not chosen.
