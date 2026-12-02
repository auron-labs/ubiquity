# Parity

Rule-to-test mapping, executed results, and evidence. Reference: Unison v2.53.8
(`36bdb88f`, `.ref/unison-src`). Port binary: `unison` built from this repo.

## Harness

Final TODO qualification (2026-10-27): `parity-results/run-dzmi39x3/` has
**1,670 passing / 0 failing checks**, zero skipped/incomplete checks, a terminal
package pass and actual runner exit 0. The run began from clean commit
`f6b92ae94ef143314bc059d4147fcc0a0f3805f2`. All 233 execution inputs match
that commit and frozen image
`sha256:0abd2598c4265d741de8f609884b71891bb68e349f24575a50b2660bb773472d`;
source digest is `3aaa3b8a3ac2bb49a5c828e1800808a4b2b62b1a975b3cf63a3faae577a2967d`.
The final documentation commit changes none of those inputs. Reference remains
`36bdb88f96477d121d5d7b49a93fc5e316b6534c`, built with OCaml 4.13.1;
Go is 1.26.0, Pkl 0.32.1, and nss_wrapper 1.1.12-1. Execution is unprivileged,
with real SSH, isolated replicas/state and no external runtime network.

Required workflows include comparator sensitivity, 36 bounded-model pairs,
10 retry cases, four reference/port lock cases, two native physical-alias
cases, 24 named/numeric namespace cases, 34 private-option refusals, real
terminal interactions and native/reference local/SSH selftests. These counts
measure checks, not features or universal compatibility. Both alias cases
fail against the earlier binary. A focused reference-lock fixture failure
was caused by selecting the first printed archive rather than the client's
explicit root; the corrected fixture passes without weakening refusal/data
assertions.

Final host build, race suite, vet and six Python tests pass; pinned Pkl and
umask 022 are recorded in `host-validation.json`, with retained host logs.
`source-fingerprint.json` records image/source/runner hashes. Report SHA-256:
`b0e153b66e1bc09bc69fc9b5b33cb318898e1527a45fbf39d3891c79d1fa0f0d`.
The compact committed record is [completion evidence](evidence/todo-completion.json).
Watchman-rs was not requested. Scope/adoption/platform limits remain explicit
in [SCOPE-AUDIT](SCOPE-AUDIT.md); pending choices are not assumed approved.

Public-surface completion follow-up (2026-10-27): retry and archive-locking
run `parity-results/run-esumcy5d/` completes with **1,610 passed, zero failed,
skipped or incomplete**, actual runner exit 0. Its environment records commit
`d3cadf86c543cae653ebb77da1c9de2f03af7877` and Docker image
`sha256:94d66e65459df8516133b5beb5e12a6bd284f35ea82beda45cbdea35f959fee3`.
The interrupted earlier retry run `run-84s7n3so` retains 1,580 passed and one
incomplete check, no terminal package result, and a recovered incomplete
report; it does not qualify source.

Named ownership adds 24 distinct-UID/GID namespace comparisons; all 85
focused ownership/upstream local/SSH checks pass. Four default/false name
cases fail against the earlier binary. Private-option cleanup adds 34
reference/port refusal checks; all 62 focused refusal/manual checks pass.
Full runs `run-lhudgfgx` and `run-s7vwx_1w` completed with 1,634 and 1,668
passes respectively, zero failures/skips/incomplete and runner exit 0. Their retained
source fingerprints match 232 and 233 files respectively against their
committed source and frozen Docker images. The latter snapshot digest
is `3a2107df7a2962f9422cdaeeed99f39182a8d9bf3d0f2555e3d0110c0280a301`;
the host runner remains
`968ececab51db826cc19b913f4d1cfb2f714eb3fea583ef7708d8b3b8b8d434b`.
These earlier snapshots do not qualify the later physical-lock change by
themselves; the final run above does. See [SCOPE-AUDIT](SCOPE-AUDIT.md)
for the public inventory, consumer audit and concrete adoption choices.

Baseline refresh started 2026-10-26 from clean revision
`1f77c1c94a07c62f5865e8a1fe7b5cb8ba7b32e2`. Host: unprivileged UID 1000,
Linux amd64, Go 1.26.0, Python 3.12.3, Git 2.43.0, OpenSSH 9.6p1,
Docker client/server 29.9.2. The disposable reference checkout was verified
at `36bdb88f96477d121d5d7b49a93fc5e316b6534c` (v2.53.8).
`python3 scripts/parity.py` completed all test execution: **360 passing / 92
failing leaf checks**, zero skipped or incomplete. Reports, raw test events
and build diagnostics are in `parity-results/run-170hbogz/`. The parent runner
handle disappeared before reporting; `scripts/parity.py`'s `summarize` and
`write_report` functions regenerated the reports from the complete retained
events, including the terminal package failure. This recovery and inferred
exit status are recorded in `report.json`'s environment metadata. Container
image: `sha256:0a5b4b9e4a54a5093e4adae85ed34060382e5ee5efc60ee4e8e428e6b2b86713`.
The environment used disposable replicas and state, unprivileged container
execution, real loopback SSH, and disabled external runtime networking.

Failure groups match the documented baseline exactly: configuration 36,
interrupted-copy recovery 2, terminal interactions 8, moves 42, other upstream
scenarios 3 (`atomic-directories-force-newer` local/SSH and SSH `rpc-merge`),
and unsafe fastcheck 1. No new failing group was observed. The pass count
differs from the old optional-lane report because this run includes the newer
backup-xattr check and excludes the three optional Watchman-rs checks.
Watchman-rs was not requested; its optional qualification remains separate.

## Post-qualification runs and new tests — 2026-11-17

Full Docker runs with real loopback SSH and the pinned reference, in a
disposable Linux VM (8 vCPU, 16 GB, kernel 6.8, Docker 29.7.0). Each report
records an empty working tree and the 60m suite timeout. Run
`parity-results/run-bnfo78o4/` (commit `a527dbd`, the content of #38 and #34)
has **1,672 passing / 1 failing**, zero skipped or incomplete: the port timed
out after 30 s during a single-file local copy in
`TestFractionalTimes/modern-epoch-time-write`. Run `run-vnt_9g32/` on the same
commit has **1,673 passing / 0 failing**. Run `run-_ozm5mjq/` (`4cc9f10`, the
content of #35) and run `run-f1kl3h9u/` (`1a87162`, a local merge of `4cc9f10`
and the #36 branch) each have **1,692 passing / 0 failing**, zero skipped or
incomplete. Run `run-zm9nh_8y/` (`362e681`, main after #36) has **1,692
passing / 0 failing**. Run `run-u62ji3oh/` (`3d5b26b`, a local merge of
`362e681` and the #39 branch whose tree is identical to main `14557fc`) has
**1,704 passing / 0 failing**, zero skipped or incomplete.

The failure did not recur in the five later runs or in 300 local repetitions;
its cause is unexplained.

New tests: `TestInvariantChecks` and `TestSyncInvariants` (post-sync
invariants, [INVARIANTS](../test/parity/INVARIANTS.md)); `TestRandomHistories`
and `TestRandomRegressionTimesAfterCopy` ([RANDOM](../test/parity/RANDOM.md));
`TestTimesToggleScenarios` and `TestSSHTimesToggleScenarios` (C-META-2);
`TestConfirmBigDelIgnoredEntries`, `TestConfirmBigDelRequestedPaths` and their
SSH twins (C-REC-20). With the local runner on `14557fc`, `TestRandomHistories`
passes for seeds 1 to 200 at 20 rounds.
`TestQualificationCrashRecovery` is built only with tag `qualification` and is
not in these runs ([RELEASE](../test/parity/RELEASE.md)); it fails for the port.
Open gaps: crash leftovers (C-PROP-6, D-8), the unexplained timeout above, and
no SSH variant of the random histories. See [STATUS](STATUS.md).

## Native selftest and shared fixture corpus — 2026-10-27

Full comparison: **1,596 passing / 0 failing checks**, zero skips/incomplete,
runner/container exit 0 (`parity-results/run-b9vi8ma8/`). The 21 new executable
checks cover automatic/provided roots, a complete local/SSH native suite,
profile/Pkl bypass, last-boolean behavior, testserver/version priority, missing
profiles and refusal before clearing unsafe roots/backups. The native command
uses the same source-derived fixture functions as the parity runners, including
unsafe-fastcheck, backups, links, moves and remote RPC cases; it does not execute
the OCaml test API or depend on a Go test binary. The source-derived data retain
their upstream attribution. Fixture writes preserve inode/mode, and native
regressions verify assertion sensitivity and malformed-stream recovery.

Host build, full race tests, vet, six Python tests and diff checks pass. Image
`sha256:f35c7d708119e13058570e6380a6d984b3300dacdd45d0c99b393af498129eff`
matched all 221 execution files; source digest
`e5018368a177d30bf6df7e3fb2f583f304a78629266b7c63fac865bb18a0cf87`
and runner hash are recorded in `source-fingerprint.json`. Protocol 0.10.0
adds backup-directory resolution and bounded test-fixture writes. This does not
close the later retry/identity/locking consumer audit by implication.

## Preference-file actions and corrected directory roots — 2026-10-27

Full comparison: **1,575 passing / 0 failing checks**, zero skips/incomplete,
runner/container exit 0 (`parity-results/run-1dbw477s/`). All 44 new file-action
checks pass locally/over SSH: nested and optional directives, exact-name and
`.prf` fallback, argument-order precedence, ignored files from both Pkl and
fragments, roots supplied by fragments, initialization failures, profile creation
and early version bypass. Fragments retain Source preference syntax; native
profiles remain Pkl. Unrelated profile settings are preserved.

This run also qualifies the corrected root guard and all 44 directory-root
lifecycle checks. The 14 failures in the previous root snapshot are resolved.
Host race tests, build, vet and six Python tests pass. Image
`sha256:08ae669bbe05a6f8cc0c79a63a47997bd4d9e5f522767cb31a76016d3ac5afd6`
matched all 211 execution files; source digest
`b9fd3cca53da2f8894ef6c0e5b701f83c4baffd64f9a1bf723fe460d464b0747`
and runner hash are recorded in `source-fingerprint.json`. Later fixture sharing,
selftest implementation and help descriptions are outside this snapshot.

## Earlier directory-root regression — 2026-10-27

All 44 `TestDirectoryRootLifecycle` local/SSH executable checks pass. The first
full snapshot, `run-hsdor14t`, exposed a deletion-guard regression: an unchanged
empty directory's own archive row was counted as former contents. This blocked
normal copies and retry paths. The guard now ignores that row while retaining
protection when the root itself is absent. All 124 focused root, timestamp,
logging, resume and preference-file checks pass after the correction, as do
native race checks. The failed full report and its 208-file fingerprint remain
intact; they do not qualify the correction. A new full run is required.

## Archive diagnostics — 2026-10-27

Full comparison: **1,487 passing / 0 failing checks**, zero skips/incomplete,
runner/container exit 0 (`parity-results/run-y6q3v3n4/`). Four local/SSH
lifecycle checks run both engines: per-root dump names and host locations,
empty and loaded history before scanning, continued synchronization, boolean
precedence, connection-only bypass, ignored history and write-failure recovery.
Native SSH coverage also checks multi-frame streams, aborted writes, private
permissions and preservation of the previous dump. Native JSON is asserted
separately; its bytes are not compared with Source's diagnostic format.

Host race checks, build, vet and six Python report tests pass. Image
`sha256:03efbe48c1d4cfe8b292254216585068298fe349fb1184daa14ca11ce11d5f08`
matched all 203 execution files; source digest
`02ef9e65d16877099c233f27bf4c9ef7a6a5811d03523bfd89cffbfbb270a6ec`
and runner hash are recorded in `source-fingerprint.json`. Protocol 0.8.0
requires matching peers. Subsequent canonical-root work is outside this snapshot.

## Preference documentation and early scalar precedence — 2026-10-27

Full comparison: **1,482 passing / 0 failing checks**, zero skips/incomplete,
runner/container exit 0 (`parity-results/run-8u72dyw2/`). The 32 new executable
checks cover native TeX/mdoc generation, output streams, false/presence behavior,
short/full/unknown formats, version/docs priority and last scalar values.
Documentation must exit before profile loading and state creation. A repeated
UI option ending in text must perform the requested synchronization; an earlier
graphic value must not override it. Native text/schema is separately asserted
and is not verbatim Source preference prose.

Host race tests, build, vet and diff checks pass. Image
`sha256:73234765141ae1b49e64729cdddd7a5ed298d9e92acc3a29d67b4b83fa571b24`
matched all 197 execution files; source digest
`638856bff5a2a4ca23545121a014a686950943166e51719006c0be9612a1c7f1`
and runner hash are recorded in `source-fingerprint.json`. Subsequent archive
diagnostic/protocol changes are outside this snapshot and require qualification.

## Connection-only diagnostics — 2026-10-27

Full comparison: **1,450 passing / 0 failing checks**, zero skips/incomplete,
runner/container exit 0 (`parity-results/run-563pzgg5/`). The 13 new comparisons
exercise local/SSH connection-only runs, alias/boolean precedence, quiet modes,
preference/SSH failures and inactive socket listeners. Connection-only runs
neither create archive state nor propagate changes; later ordinary runs retain
deletion history. Repeat scheduling and scan-only mountpoint checks are bypassed.
Source does not calculate/show archive hashes before this early exit.

Native unit checks preserve archive bytes and target contents. Host race tests,
build, vet, six Python report tests and diff checks pass. Image
`sha256:cf6d6e39e2fdcb3a22ed3ad19b59d40c43476750aa5c4e38b27f26824079e3b7`
matched all 194 execution files; source digest
`033ac9c93cb2534ee21fad6cf5af0a308bbf790398a3651a022ff974c96d3c43`
and host runner hash are in `source-fingerprint.json`. The overall budget is
25 minutes in both local and Docker runners, giving margin after the preceding
1,437-check run took 1,151 seconds. Each CLI command still has a 30-second
deadline. Subsequent preference-documentation work is outside this snapshot.

## Help, option syntax and native documentation — 2026-10-27

Full comparison: **1,437 passing / 0 failing checks**, zero skips/incomplete,
runner/container exit 0 (`parity-results/run-1rw2rpn_/`). The 56 new executable
checks cover help exit/ordering, attached values, earlier/later argument errors,
literal values, stdout/stderr separation, rejected GNU option prefixes and
bare dashes, all eleven Source manual topics and unknown topics. Help and
documentation must not create state. Native `-doc all` must include meaningful
Pkl, SQLite, transport, option and schema instructions; native prose is not
a claim of verbatim manual parity.

Host race tests, build, vet and diff checks pass. Image
`sha256:0356d019777506ed2a5e76a97897b71ec5695c4ea0ad8dc4b35df617dd736d32`
matched all 192 execution files; source digest
`32046f19126ee7c7fa8bb8129e90d02dd283d7ad44bbc2249b093160dbffdaed`
and host runner hash are recorded in `source-fingerprint.json`. This run used
the existing 20-minute overall budget and completed in 1,151 seconds. Individual
CLI commands retain their 30-second deadlines. Subsequent auxiliary-command
work is outside this snapshot and needs its own full run.

## Histories relocated before canonical upgrade — 2026-10-27

Full comparison: **1,381 passing / 0 failing checks**, zero skips/incomplete,
runner/container exit 0 (`parity-results/run-81216ois/`). All 56 archive-identity
CLI checks pass, including 24 new local/SSH checks that move either or both
roots before the first canonical-identity upgrade and reverse their order.
Port fixtures restore the legacy hashed filename and raw-root metadata;
upstream retains its own native history. Both engines must propagate a
recorded deletion. The port also preserves the database inode and restart
identity. This does not test cross-implementation archive reuse.

Eight new native unit cases exercise an open WAL observer, crossed alias
orientation and refusal of duplicate histories before file/database changes.
Session/state race tests, host build, vet, six Python report tests and diff
checks pass. Image
`sha256:acc9780d9b19f0c8c8d26712448fd26fd0602300541a51b917625c06b9296b3c`
matched all 189 execution files; source digest
`184eae3dc66ca684fd771ce9ee32388deab0346aa70fe4660330694f36cd1d2a`
and host runner hash are in `source-fingerprint.json`. Later help/manual work
is outside this snapshot.

Legacy SSH URI reconstruction retains the current connection address. Earlier
usernames, connection hostnames or ports cannot be recovered from a canonical
host/path alias alone. Those transitions, and arbitrary aliases without old
paths, remain unqualified; no claim of universal migration follows from these
path-relocation cases.

## Empty and unset environment values — 2026-10-27

Full comparison: **1,357 passing / 0 failing checks**, zero skips/incomplete,
runner/container exit 0 (`parity-results/run-5qntzq2w/`). The 26 new executable
checks cover empty state paths before local/SSH work or server startup, empty
central-backup overrides versus unset values, exact backup contents and
precedence, and missing HOME before help/version/argument parsing. Server
state-creation failure exits 1; normal startup exits 3; missing HOME without
UNISON exits 2 before parsing. Empty values remain present. Linux evidence
does not establish Windows home-directory rules.

Image `sha256:2c86b4c921d8a70fe536c377d9eb879fd87cd1323f552452a5976ab703e98111`
matched all 188 execution files at freeze; source digest
`99de660dc24b1d158e65c596f159faa38718dbf9cebe21f790190f3c4cbfdcc5`
and host runner hash are recorded in `source-fingerprint.json`. Host race
tests, build, vet and diff checks pass. The backup-failure safety regression
now unsets overrides explicitly, preserving its blocked-directory and
unchanged-destination assertions. Later legacy-relocation changes require
their own qualification.

## Fractional timestamps — 2026-10-27

Full comparison: **1,331 passing / 0 failing checks**, zero skips or incomplete
checks, runner/container exit 0 (`parity-results/run-tvum6ckk/`). Twenty new
local/SSH comparisons cover fractional tolerance, no-op archive refreshes,
negative-time failures and recovery, epoch zero, microsecond writes, and
float-rounded older/newer conflicts. Host race tests, build, vet, six Python
report tests and diff checks pass.

Image `sha256:6d4c127d083d21dc3fb56f49985beab5ac724e1aaccdd1c27d2185682607553a`
matched all 187 source/harness files at freeze; source digest
`a7f3683c65dfd2cd480d85fdf43d2ab4865826200db80b78f45a012fd73380d5`
and host runner hash are recorded in `source-fingerprint.json`. Subsequent
environment changes are outside this snapshot and require their own run.

The negative-write case asserts private staging contents, permissions and
names separately: the local port cleans its failed temp, while the reference
and the port's resumable SSH path retain staging. User-file trees, source
survival, absent destination and retry/recovery remain checked. The initial
run `run-5qknapzv` exposed a test assertion that wrongly required zero-padded
hashes; it was deliberately interrupted after 755 passes, one failure and one
incomplete check. Corrected assertions then passed 60 repeated focused checks
and the complete run above. The failed/incomplete evidence remains intact.

## Source pattern language and mapped preferences — 2026-10-27

Full comparison: **1,311 passing / 0 failing checks**, zero skips or incomplete
checks. Evidence:
`parity-results/run-2f4hvyh_/{report.json,report.md,events.jsonl,runner.log}`.
All 78 added local/SSH checks pass. The initial 52-check characterization found
48 port failures; later checks exposed additional Source cache/selector behavior
that was implemented rather than replaced with conventional regex behavior.

PATHSPEC now uses Source's last space-delimited value separator, exact type
prefixes and ASCII whitespace rules. Bare arrows and nonbreaking-space names
retain their meaning. Regex validation follows the byte grammar: classes,
collating elements, restricted escapes, mandatory first atoms and tagged count
arithmetic. Dot and BelowPath descendants include newline bytes. Source-derived
symbolic matching handles large/nested counts and cached line-anchor behavior;
repetition counts do not expand allocations. Compatible expressions still use
Go's engine. Concurrent cached matching has a race-enabled regression.

Direction predicates retain missing versus explicit empty associations. A
matched direction with no association fails before propagation with exit 3,
matching the reference's uncaught lookup failure; an unmatched clause is inert.
Global force wins over prefer, forced partials win over preferred partials, and
partial cancellation combines all mapped roots. File assertions cover successful
selection and failed/skipped operations without losing original data.

Protocol 0.7.0 requires peers with these scan semantics. The overall corpus
budget is now 20 minutes, with the per-CLI deadline still 30 seconds: the prior
full run used nearly 15 minutes before this coverage was added. Host build,
full race suite, vet, six Python report tests and diff checks pass.

The executed image is
`sha256:239a63db518e2b6b342e0f273255ee0f8bcd7b2f04b5e72cf1131d5c130f2b75`.
All 183 compared source/harness files matched at image qualification; SHA-256
digest `9ff354a381d46e5d035094eddf7afba072a294cf7c0310fb26e995b48d66dba1`
and the host runner hash are retained in `source-fingerprint.json`. Upstream
attribution headers were subsequently added to two translated Go files; their
executed bodies remain byte-for-byte identical, as recorded in
`attribution-only-changes.json`. The missing `LICENSE.upstream` artifact is
restored. Execution used disposable replicas/state, an unprivileged Linux user,
real loopback SSH and disabled external networking. Optional Watchman-rs was
not requested. Fractional-time, public-surface and final-audit gates remain open.

## Remote command text and SSH arguments — 2026-10-27

Full comparison: **1,233 passing / 0 failing checks**, zero skips or incomplete
checks. Evidence:
`parity-results/run-server-command-recovered/{report.json,report.md,events.jsonl,runner.log}`.
All 12 new checks pass, along with existing SSH preferences, argument parsing
and versioned-server selection. The focused run passed 68 test nodes.

Configured `servercmd` now follows Source command-text semantics rather than
being quoted as one executable path. Append the version suffix and server
argument, then apply the existing space/backslash splitter; the remote shell
later interprets the resulting text. Tests cover arguments, quotes, whitespace,
conditions, consumed/doubled backslashes, trailing escapes and version suffixes,
including failure without replica changes. A real SSH wrapper captures and
checks Source argument ordering and literal quote-token boundaries. The
omitted-command default still quotes the port's own executable path.

The original runner handle/process and temporary log disappeared; its retained
`run-1acom60t` events end without completion. That attempt is explicitly
incomplete and does not qualify compatibility. A live full-corpus container of
the same image was found, verified and adopted without restarting it. Its
separate complete Docker event stream and actual exit code 0 were captured;
the existing report functions regenerated the reports. `recovery.json` records
this provenance, and `container-exit.txt` retains the observed exit code.
The build diagnostics were copied from the earlier build of this exact image.

The image is
`sha256:967fe8f82503d31cdd02e66e26b7c366a06fbb6043b3b0ae6ddebeb260fecd5b`.
All 179 compared source/harness files match; SHA-256 source digest
`fc60a2e47306266423d03f4f456eeb13019e03f12fe1bf09a588d149a47571bf`
is retained in `source-fingerprint.json` and was revalidated during recovery.
Execution used disposable replicas/state, an unprivileged Linux user, real
loopback SSH and disabled external runtime networking. Host build, affected
race tests, vet, six Python tests and diff checks pass; their logs are retained
with the recovered run. Optional Watchman-rs was not requested. Scope closure
and final-audit gates remain open.

## Default-profile persistence — 2026-10-27

Full comparison: **1,221 passing / 0 failing checks**, zero skips or incomplete
checks. Evidence:
`parity-results/run-7wfl1m_a/{report.json,report.md,events.jsonl,runner.log}`.
All ten new executable checks pass, as do the existing profile-selection,
FAT-default and real-terminal workflows.

Fallback invocation creates a private native `default.pkl` before validating
roots. The file amends a content-addressed embedded schema; CLI values remain
temporary. Existing files are not replaced, and a later interactive chooser
loads saved edits and roots locally or through real SSH. Creation failures
are fatal. Explicitly naming a missing `default` remains exit 1 with no new
profile. Unit regressions verify permissions, schema validity, saved/temporary
values and failure without changing an existing blocking file.

Host build, affected race tests (`prefs`, `session`, `cmd/unison`), vet and
diff checks pass. The image is
`sha256:84511c7854867a676695dd037975ef5e256ed38924151fe3a0f9f2fbdf317b02`.
All 179 compared source/harness files match, with SHA-256 source digest
`dc503e3d832aa58636c93123701420012ef719ac2561686dead132c2bb7f99e9`
retained in `source-fingerprint.json`. Execution used disposable replicas/state,
an unprivileged Linux user, real loopback SSH and disabled external networking.
The Pkl-format decision and remaining public-surface/final-audit gates remain
open. Optional Watchman-rs was not requested.

## Native moves — 2026-10-27

The four native propagation/reversion cases now use destination renames and
preserve identity. Noneligible cases retain the ordered compound fallback;
only a structured cross-device EXDEV selects fallback after a rename attempt.
Other rename failures preserve the old data/history. Safe replacement verifies
approved snapshots and retains incompatible targets through rollback staging.
The previous common subtree is relocated independently for both replica
orientations before setting root properties, so property failure retains the
completed rename and changed directory-child properties remain pending.

Focused local/SSH metadata comparisons pass: root-only directory properties,
next-sync child changes, forced reversion, file mode/time changes, selected-path
parent permissions/xattrs, and the Source decomposed-name failure after a
completed NFC rename. Positive inode checks remain enabled. Host regressions
also cover reversed roots, post-scan edits, EXDEV versus permission failure,
and history retained after property failure. Wire tests preserve existing
ENOENT/EACCES predicates and typed EXDEV; arbitrary error text cannot select
fallback. Protocol 0.6.0 requires matching updated Go peers.

Host `go build ./cmd/unison`, `go test -race ./internal/... ./cmd/...`
(with `PKL_EXEC=.ref/pkl`), `go vet ./...`, six Python report tests and
`git diff --check` pass. Actual cross-device filesystems are not exercised by
the injected-error regression. Optional Watchman-rs was not requested.

The earlier full run `parity-results/run-_imk64oz/` passed **1,209 checks**,
zero failures/skips/incomplete, resolving all 34 previous native-move failures.
It predates the selected-path parent-xattr fix and final safety-test additions;
it does not qualify those later changes. The final run in
`parity-results/run-bagme4j6/` passed **1,211 checks**, zero failures, skips
or incomplete checks. It retains `report.json`, `report.md`, `events.jsonl`
and `runner.log`. Execution used disposable replicas/state, an unprivileged
Linux user, real loopback SSH and disabled external runtime networking.
Its image is
`sha256:65c5983f35f428184eea832a35e0eae2b8a979dc0ad50f1717e8fd557455b52c`.
All 177 compared source/harness files match; SHA-256 source digest
`b42a0d173b198cdc6175dd6f6f38fdc4005e3ee1ea6fad79db6d50c55446dbc0`
is retained in `source-fingerprint.json` beside the report.

## Move grouping and compound fallbacks — 2026-10-27

Full comparison: **1,167 passing / 34 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-3s0z_dm9/{report.json,report.md,events.jsonl,runner.log}`.
Eight fallback-only move failures are resolved; no new failures remain.
The 34 remaining checks require native move counts/identity. All configuration
checks and all 24 added grouping/diff checks pass.

`moves-experimental` now pairs creates/deletes before direction overrides,
retains the source's old/new/conflicting anchor, and keeps the other row as
part of one decision. Matching uses real file fingerprints/inode preferences
and normalized recursive directory content, excluding property differences,
empty creations and symlink candidates. Unknown digests outside a candidate
subtree do not invalidate it. The SHA-256 tree representation follows the
port's fingerprint model, rather than the private OCaml hash encoding.

Compound fallback executes ordinary copy/delete actions in source order,
checkpointing each success and stopping at failure, while recording one UI
decision/audit row. Display annotations, time choices, sorting estimates,
details and diff use the moved object's current data/name as appropriate.
Native rename propagation is not implemented by this slice.

The focused upstream move run matches all decision counts, decisions and
replica data; eight previously failing fallback-only variants now pass.
The other 34 still fail native move counts/identity. Sixteen added local/SSH
comparisons cover disabled/empty/symlink controls, nonempty directories with
empty files, conflict anchoring, hidden-path overrides and archive reloads.
Eight terminal checks exercise diff from either replica's new location in
both input modes. These pass, as do host units, affected race checks and vet.

The image is
`sha256:f9bac5513479d269aa213536a0de3602680051b33515ee4815ec298c7fcb5efb`.
All 175 compared source/harness files match; SHA-256 source digest
`be7c4f4cb90a64f00582a0dd86eeb569d520971e18d8fccdd67caab745946b3c`
is retained in `source-fingerprint.json` beside the report. Execution used
disposable replicas/state, an unprivileged Linux user, real loopback SSH and
disabled external runtime networking. Watchman-rs was not requested.

## Move characterization — 2026-10-27

The remaining 42 failures are 21 variants in each local/SSH lane, sharing
missing move grouping and native rename propagation. The non-rename control
passes in both lanes. Sources `moves.ml:144-445`, `transport.ml:115-276`,
`files.ml:781-934`, `recon.ml:30-65,820-835` and
`uicommon.ml:221-292,362-425` define C-MOVE-1 through C-MOVE-5 above.

Four cases cover propagating/reverting moved-out/moved-in rows. Overwriting
targets and conflict anchoring determine the retained row and whether a
native rename is possible. Reverted overwrites and changed move sources
instead use ordered copy/delete subactions within one decision. Recognition
precedes overrides; unknown/pseudo/empty/symlink candidates do not imply file
moves. Native success must preserve identity, then relocate common archive
history before applying root properties. Changed directory-child properties
are intentionally left for the next sync. EXDEV alone selects rename fallback.

Go tracing found flat scan/update maps, archive-backed prior metadata,
reconciliation overrides already isolated at the end of `Reconcile`, existing
local/SSH `Target.Rename`, snapshot verification and `CommitReplacement`
rollback, per-action archive transactions, and native-move audit expectations.
Implementation remains pending; no new passing behavior is claimed by this
characterization. The last qualified full report remains `run-udj5r431`.

## Diagnostics and measured phase timers — 2026-10-27

Full comparison: **1,135 passing / 42 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-udj5r431/{report.json,report.md,events.jsonl,runner.log}`.
All five diagnostic configuration failures are resolved, with no new failures.
Every configuration check passes; the remaining failing group is moves (42).
All 42 new local/SSH diagnostic comparisons and the new parser regression
pass. Host units with native Pkl, affected race checks, vet and comparator
sensitivity checks pass.

Debug preferences now select real update/reconciliation/copy diagnostics.
Source module qualifiers, case sensitivity, generic messages and timestamps
are implemented; verbose scan output reports actual metadata and detected
fingerprints, including whether they are pseudo-fingerprints. Debugging echoes
logging-only messages even in silent/terse mode and with action logging
disabled. Timers measure collecting changes and actual propagation, with
two-decimal elapsed seconds; silent/terse suppress them. Debug and timer
messages stay out of the action log. Bodies, durations and phase decomposition
describe the Go implementation, rather than claiming OCaml-internal fidelity.

The new comparisons exposed a harness false positive: the decision extractor
treated upstream `[copy] copyRegFile(...) -> (... padded properties ...)`
as another UI row. Exclude bracket-prefixed trace/log records; dedicated
regressions preserve real rows with bracketed filenames, existing arrow/order
sensitivity and content/mode sensitivity. Exact decision counts and replica
assertions remain enabled.

The image is
`sha256:02e734712de10fa401166219017a5772e8d6471c56e53016e522e5e7bf97fee4`.
All 170 compared source/harness files match; SHA-256 source digest
`9922e5d565168ec6c6ddaad598c08c8345b4c3233c4ba877a680a90a2d777954`
is retained in `source-fingerprint.json` beside the report. Execution used
disposable replicas/state, an unprivileged Linux user, real loopback SSH and
disabled external runtime networking. No optional Watchman-rs qualification
is claimed. Passing diagnostic checks does not claim every OCaml-internal
trace message or identical runtime timings.

## SSH launch preferences — 2026-10-27

Full comparison: **1,087 passing / 47 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-l9r9kosa/{report.json,report.md,events.jsonl,runner.log}`.
Both SSH launch configuration failures are resolved, with no new failures.
Remaining groups: diagnostics configuration 5, moves 42. All six new
comparisons pass; host units, affected race checks and vet pass.

`sshargs` now uses upstream space/backslash tokenization instead of shell quote
grouping. Quotes and tabs/newlines remain literal bytes; trailing backslashes
are discarded. `addversionno` appends the client's application `X.Y` version
to the server executable. The CLI, log header and suffix share one version
definition, independently of wire version 0.5.0. D-10 is resolved.

Source rules: `remote.ml:1825-1858`, `ubase/util.ml:480-500`. Unit regressions
exercise the tokenizer; CLI comparisons verify escaped-space and trailing-
backslash success, literal-quote failures, versioned/unsuffixed executable
selection and missing-suffixed-server failure before replica writes.

The image is
`sha256:c8fb14ae1055cae9d431e6bc29828830b7500b01e8145323597ae1ed668caffd`.
All 166 compared source/harness files match; the SHA-256 digest
`1165f075f0abd537bb84a6441c9b80701bcdf7949c098f8ba23dc87cc2af9dac`
is retained in `source-fingerprint.json` beside the report. The run used
disposable replicas/state, an unprivileged Linux user, real loopback SSH and
disabled external runtime networking. No optional Watchman-rs qualification
is claimed. Raw `servercmd` command-string handling remains part of the
public-surface audit, separately from these verified preferences.

## Action logging — 2026-10-27

Full comparison: **1,079 passing / 49 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-1mjvwyld/{report.json,report.md,events.jsonl,runner.log}`.
The two configuration logging failures are resolved, with no new failures.
Remaining groups: configuration 7, moves 42.

`log` and `logfile` now reach a process-owned action logger. Startup headers
retain raw roots, including on unchanged runs. Transfers log begin/end records,
canonical source/destination roots, summaries and skip/failure details; merges
log commands, output and exit status. Logging remains enabled in silent mode
and console actions remain enabled with `log=false`. Files append with mode
0600 on creation. Missing logfile parents are fatal before propagation;
write errors are ignored. SIGUSR1 closes the current descriptor for rotation.
Relative names reopen on each write, preserving the source comparison quirk;
absolute names keep their descriptor across repeat-mode runs.

Ten new local/SSH comparisons pass (`TestLogging`, `TestSSHLogging`), covering
empty runs, copy/update/properties/delete/conflict lifecycles, silent/terse/
disabled logging, appending and missing-parent failures. Unit regressions also
cover file permissions, ANSI stripping, relative/absolute rotation and actual
SIGUSR1 delivery, ignored `/dev/full` write errors, and pre-propagation failure.
Host units with native Pkl, affected race checks, vet and six Python tests pass.
The first full run (`parity-results/run-pq60ckq4/`) found a new automatic-color
failure: the fatal-diagnostic writer hid stderr's terminal descriptor. Resolve
color before wrapping stderr. All 34 targeted logging and terminal-color
checks pass after that fix. The subsequent `run-79gz74ws` was stopped after
review found the relative-state-directory rotation edge case; its incomplete
report does not establish compatibility. Preserve `./` when resolving relative
log names, rather than cleaning it with `filepath.Join`; a focused regression
and race test pass. The final full run above qualifies the corrected revision.

The image is
`sha256:ce0d79becbda2577575edf981d3f0d37ff5f9a45797a89e882484e7762f8e4da`.
All 164 compared source/harness files match the working tree; SHA-256 source
digest `6be392bf3c3891afe9e1c51eafc5cde7222d99e2c0cceec4d788fb6fc71764b9`
is retained in `source-fingerprint.json` beside the report. Execution used
disposable replicas/state, an unprivileged Linux user, real loopback SSH and
disabled external runtime networking. Watchman-rs was not requested.

The file identifies the Go runtime/version. Exact upstream scheduling of
concurrent action records and debug-message output are separate requirements;
passing these comparisons does not establish those behaviors.

## Permanent text-UI ignores and native persistence — 2026-10-27

Full comparison: **1,067 passing / 51 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-lbgmyg3p/{report.json,report.md,events.jsonl,runner.log}`.
The failing set is unchanged from `run-9b6ybi86`: configuration 9, moves 42.
All 145 added comparisons pass: permanent-ignore lifecycle cases through
both engines/local/SSH (108), file-root commands (12), real terminal modes
and save-error acknowledgement (16), ignored-root/exception scopes (6),
native profile-field comparisons (2), and the `addprefsto` CLI probe (1).

Checks cover literal metacharacters, invalid filename bytes, extensions and
dotfiles, prior reviewed choices, active selectors, `ignorenot`, named and
extensionless profiles, destination profiles, links/permissions, failed saves
and EOF. Forced restarts verify persistent rules; removing them verifies
retained conflict history. PTYs establish that already-planned directory
contents still transfer and that saved rules apply on the next scan. Retained
source quirks include repeated current rows and partial failure when a duplicate
is propagated. See C-CLI-19, C-DET-9 and C-PAT-2.

Native Pkl tests preserve program source, markers embedded in strings and
interpolation, profile inode/mode/link identity and concurrent additions. They
also round-trip byte/control-character rules. A manual probe additionally
round-tripped literal quote/hash/interpolation sequences. These native format
checks are distinct from upstream `.prf` line encoding. New profiles amend an
embedded, content-addressed schema; existing `ignore` expressions remain intact.
Ordinary fallback creation of `default.pkl` remains the D-1 scope question.

The source-preservation guard and peer-version boundary were checked after
earlier successful behavior runs `run-j02m0ium` and `run-cbe25gmg`; the final
evidence above includes both. Protocol 0.5.0 requires matching updated Go
client/server binaries, preventing older glob/root-ignore rules from silently
changing remote scan results. All 159 compared source/harness files match the
final image (`source-fingerprint.json`). Host units with Pkl 0.32.1, affected
session/prefs/pred/scan/server/replica/daemon race tests, vet and six Python tests
pass. Runtime networking is disabled except real loopback SSH; Watchman-rs was
not requested. This does not qualify native non-Linux filesystem behavior or
every profile-edit/I/O fault.

## Canonical archive identity preferences — 2026-10-26

Full comparison: **922 passing / 51 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-9b6ybi86/{report.json,report.md,events.jsonl,runner.log}`.
Four failures from `run-jwzxw73n` are resolved: local/SSH `clientHostName`,
local `rootalias` and enabled `showarchive`. There are no new failures;
remaining groups are configuration 9 and moves 42.

All 38 added comparisons pass. `TestArchiveIdentityPreferences` checks
new/aliased client hostnames, empty CLI/profile overrides, Pkl default
resolution, last-alias precedence, relocated roots and reversed root order
through both engines over local/SSH transport (32). It checks deletion
history and canonical names/hashes, so diagnostic text alone cannot pass.
`TestArchiveAliasValidation` checks three malformed rule forms locally and
over SSH (6). Host tests check separation/reuse of history, stable replica
orientation during legacy upgrade, an already-open database observing
updates through the new name, and a shared WAL for symlink/real filenames.
See C-CLI-18. Automatic legacy lookup uses the invocation's original
physical root strings; archives that were already relocated before their
first upgrade are not qualified by these migration checks.

Host units, race checks for session/state/replica/server/daemon, vet and
Python report tests pass. The Pkl schema was updated and Go bindings
regenerated with pinned pkl.golang 0.14.0. All 150 compared source/harness
files match the image (`source-fingerprint.json`). Runtime networking is
disabled except real loopback SSH; optional Watchman-rs was not requested.
Protocol 0.4.0 requires updated Go peers to obtain canonical server identity.
Native non-Linux archive migration is not established by this container.

## Terminal suspend/resume — 2026-10-26

Full comparison: **880 passing / 55 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-jwzxw73n/{report.json,report.md,events.jsonl,runner.log}`.
The failing set is unchanged from `run-w1ce00wu`: configuration 13, moves 42.
All 12 added comparisons pass through real PTYs and both engines/input
modes. `TestTerminalSuspendResume` keeps a live parent for a separate
foreground process group so Linux does not ignore `SIGTSTP` as it would
for an orphan group. It checks the actual stop signal, canonical/echo
settings while stopped, repeated stops, profile-selection transition and
successful propagation after continuing. `TestTerminalContinueDuringPager`
checks that `SIGCONT` preserves the pager's canonical/echo settings and
that commands work after paging finishes. See C-CLI-17.

Host units, session race tests, vet and Python report tests pass. All 146
compared source/harness files match the image, recorded in
`source-fingerprint.json`. The Docker runtime has disabled external
networking and real loopback SSH; optional Watchman-rs checks were not
requested. These terminal checks qualify Linux job control in the parity
container; they do not establish native behavior on other platforms.

## Text-UI matching selectors — 2026-10-26

Full comparison: **868 passing / 55 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-w1ce00wu/{report.json,report.md,events.jsonl,runner.log}`.
The failing set is unchanged from `run-35x5fii2`: configuration 13, moves 42.
All 144 added matching comparisons pass: 32 scenarios through both engines
over local and real SSH transport (128), plus four scenarios through both
engines and terminal input modes (16). The tests check contents, permissions,
diff targets, filtered listings and retry/archive behavior after discard.
They cover dynamic direction predicates, property-only matches, stack
operations and invalid operands, bulk action failures and review resets.
See C-CLI-16 and `test/parity/matching_test.go`.

Host unit tests, session race tests, vet and Python report tests pass. The
Docker runtime uses disabled external networking and real loopback SSH;
optional Watchman-rs checks were not requested. All 145 compared source and
harness files match the image, recorded in `source-fingerprint.json`.
Permanent ignores and suspend/resume remain unfinished.

## Reconciliation and proceed-menu sorting — 2026-10-26

Final comparison: **724 passing / 55 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-35x5fii2/{report.json,report.md,events.jsonl,runner.log}`.
The runner completed with exit 1 for known remaining failures. Relative to
`run-kj6qw7t9`, the true/enabled `sortbysize`, `sortfirst`, `sortlast` and
`sortnewfirst` failures are resolved; there are no new failures. Remaining
groups: configuration 13, moves 42.

All 44 added comparisons pass: ten local/SSH priority/pattern/new-first/size
cases, two archived-directory cases, four malformed-pattern cases, 24 real
PTY proceed-menu cases and four directory-menu cases. Comparisons retain
exact listing order, exit status and resulting filesystem checks. The menu
cases skip a position after sorting and verify the corresponding unchanged
destination, establishing that actual selection and propagation use the new
order. Directory cases distinguish source-side byte totals from the larger
opposite-side total, include unchanged archive children and exclude deletions.

The initial archived-directory comparison exposed the source's sequencing:
`recon.ml:834-835` sorts before preference/constraint overrides. Initial
ordering therefore uses default directions; menu ordering uses current
choices. Host regressions additionally check partial-error priorities,
property-only/delete/reverse-copy lengths and archived/updated/replaced/error
subtree estimates.

Final host units, race-enabled session/reconciliation/scan tests, vet and all
six Python report tests pass. The prior executor's processes and image cache
were gone on resume; the Docker image was rebuilt locally with Go 1.26.0 and
the pinned upstream source. It exercised unprivileged replicas and real
loopback SSH without skips. All 142 source/harness/build-input files compared
against the final image match; `source-fingerprint.json` retains the selector,
digest and image ID. Matching selectors, permanent ignores, suspend/resume,
remaining configuration behavior, move optimization and scope acceptance
remain open. This does not establish complete text-UI parity.

## Profile selection and invocation — 2026-10-26

Final comparison: **676 passing / 59 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-kj6qw7t9/{report.json,report.md,events.jsonl,runner.log}`.
The runner completed with exit 1 for remaining known failures. Relative to
`run-wvsxw8dt`, `TestTerminalProfileKeyAndLabel/port` is resolved and there
are no new failures. Remaining groups: configuration 17, moves 42.

All 56 added checks pass: 27 profile-selection/invocation cases against both
engines, plus immediate-key selection in two real PTYs. They cover explicit,
automatic and default keys; source ordering/reserved-zero behavior;
duplicate/invalid keys; malformed, temporary and nameless files; empty and
oversized inventories; no selection, quit and EOF; buffered answers through
selection, first-sync acknowledgement and propagation; explicit-root/profile
bypass; default invocation; root accumulation/counts; profile-first positional
syntax; and filename/extensionless precedence, including actual sync direction.
Existing profile comparisons and the original key/label PTY check also pass.

Root-count checks preserve fatal exit 3. For a one-root profile the reference
raises its internal `Failure("hd")` exception; the port reports the invalid
count explicitly. The test records this diagnostic difference, not exact
message or stack-trace compatibility. Native automatic default-profile file
creation is not qualified: the port still uses compiled defaults without
creating `default.pkl`. CONTRACTS D-1 records this unresolved persistence
consequence for implementation or explicit scope acceptance.

Final host units, race-enabled session/CLI/preferences/state tests, vet and all
six Python report tests pass. A host parity subset was unavailable because the
host reference executable was absent; it establishes no compatibility. The
Docker run built the pinned reference and exercised unprivileged replicas and
real loopback SSH without skips. All 139 compared image/source files match;
`source-fingerprint.json` retains the selector, digest and image ID. Advanced
matching, permanent ignores, proceed-menu sorting and suspend/resume remain
unfinished. These checks do not establish complete text-UI parity.

## Core text UI, colors and diff execution — 2026-10-26

Final comparison: **619 passing / 60 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-wvsxw8dt/{report.json,report.md,events.jsonl,runner.log}`.
The runner completed with exit 1 for remaining known failures. Compared with
`run-rnbn54au`, the three port color failures and both port diff failures are
resolved; there are no new failures. Remaining groups: configuration 17,
profile selection 1, moves 42.

All 58 added comparisons pass: color environment overrides (8), terminal
restoration (2), per-item direction/review/skip (16), navigation/reversion (4),
local/SSH diff templates, quoting, stderr, nonzero exits and cleanup (12),
signal diagnostics (2), local edits during review (4), and first-sync archive
checkpoints across conflicts, matching entries, `ignorearchives` and EOF
(10). The existing color/diff and eight merge PTY checks pass as well.

The checkpoint cases establish that `uitext.ml:1320` commits first-sync
history after reconciliation and before any item or dangerous-deletion
prompt, even with only conflicts. Matching entries persist before item input.
The port preserves scan-refresh ordering so stale rename metadata cannot
overwrite a newly reconciled fingerprint; a host archive regression checks
both replicas after identical edits and case renames.

Final host unit tests, race-enabled session/state tests, vet and all six
Python reporting tests pass. Optional host service integrations remain
unavailable; Docker exercised unprivileged replicas and real loopback SSH
without skips. All 136 production/unit/harness/schema/build-input files
compared against the final image match; the image ID, aggregate source digest
and selector are retained in `source-fingerprint.json` beside the report.
Earlier exploratory reports do not qualify the final source.

This verifies core selection, color and diff behavior, not the full text UI.
Profile selection, bulk matching, permanent ignores, proceed-menu sorting
and suspend/resume remain pending. No scope exclusion was added.

## Shared prompt input and archive initialization — 2026-10-26

Full comparison: **556 passing / 65 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-rnbn54au/{report.json,report.md,events.jsonl,runner.log}`.
The runner completed with exit 1 for known remaining failures. Relative to
`run-278i4853`, the resolved failures are `TestConfigParity/batch/-batch=false`
and `TestConfigParity/contactquietly/-contactquietly=false`; there are no new
failures. Remaining groups: configuration 17, terminal 6, moves 42.

All six `TestTextInputInitialization` local/SSH cases pass: EOF and refusal
before first synchronization, acceptance, persistent empty/identical archives,
and the `ignorearchives` exemption. All eight `TestTextInputBufferedMerge`
cases pass: separate-line and same-line answers, rejection, fatal EOF, retained
diagnostics and a retry proving that original archive history remains intact.
Source `uitext.ml` reads command characters from a persistent buffer, and
`files.ml` retains merge working files when fatal input bypasses its normal
cleanup. Those behaviors are exercised through real CLI pipes, with exact
exit codes, filesystem comparisons and explicit file-content checks.
All eight existing merge PTY checks still pass.

Host `go test ./internal/... ./cmd/...`, race-enabled session/state tests,
`go vet ./...` and all six Python report tests pass. Optional host integrations
remain unavailable; Docker used unprivileged disposable replicas and real
loopback SSH with no skipped checks. Per-item navigation, raw terminal input,
colors, diff and profile selection remain pending; these results do not claim
complete text-UI parity.

## Boolean CLI validation and silent reporting — 2026-10-26

Full comparison: **540 passing / 67 failing leaf checks**, zero skips or
incomplete checks. Evidence:
`parity-results/run-278i4853/{report.json,report.md,events.jsonl,runner.log}`.
The runner completed with exit 1 for the remaining known failures.
Compared with `run-l01fhnm5`, the two resolved failures are
`TestConfigParity/dumbtty/-dumbtty=default` and
`TestConfigParity/silent/-silent=true`; no new failure was introduced.
Remaining groups: configuration 19, terminal 6, moves 42.

The source declares `dumbtty` with `Prefs.createBool` (`uitext.ml:25-41`)
and parses attached boolean values with `bool_of_string`
(`ubase/uarg.ml:101-104`). CLI boolean validation now rejects other literals
before opening replicas; Pkl's automatic `dumbtty` default remains available.
Conflict and problem rows use the source's unconditional display behavior
even in silent mode (`uitext.ml:418-425`). Focused parser and report tests,
all five dumb-TTY/silent configuration inputs, host unit tests, affected
race-enabled CLI/session tests, vet and six Python report tests pass.
Host optional SSH/Watchman integrations remain unavailable; the Docker
comparison used real loopback SSH and had no skips. Interactive startup
warnings and shared prompt handling are still pending.

## Explicit unsafe fastcheck — 2026-10-26

Final comparison: `python3 scripts/parity.py` completed with **538 passing /
69 failing leaf checks**, zero skips/incomplete. Evidence:
`parity-results/run-l01fhnm5/{report.json,report.md,events.jsonl,runner.log}`.
The existing `TestUpstreamUnsafeFastcheck` failure is resolved. Its new SSH
counterpart, all 20 `TestUnsafeFastcheck` local/SSH cases and both generated
configuration inputs pass. No new failing check remains. Remaining groups:
configuration 21, terminal 6, moves 42.

The exact option spelling `fastercheckUNSAFE` is now in the CLI and Pkl schema
with default false. Detection uses typed path/length identities only for
newly discovered regular files, including type changes to files. These
versions persist across copies and restarts, even after disabling the flag.
Tests exercise conservative propagation after touches, forced rehashing of
archived files, physical path spelling, profile/CLI precedence, subtrees,
metadata comparisons and both equal/different lengths. Copies compare real
transferred bytes with the current source before replacement; a pseudo-key
is not used as a content checksum. Existing pseudo destinations retain the
source's weaker comparison behavior, while read errors and destination type
changes remain failures. This is an explicit opt-in behavior, not a default
scanner change or an excluded check.

SQLite schema 3 stores pseudo provenance separately from digest bytes.
Schema-1/2 upgrades preserve history and xattrs; unit tests reopen old and new
archives and exercise hashing counts, metadata-only version retention,
destination type checks and mismatched transferred data. Final affected
scan/state/propagation/session/CLI race tests, full host units, six Python
tests, vet and diff checks pass. Host units record the same four optional
SSH/Watchman service skips; Docker comparisons use real SSH without skips.
Validation logs and `verification-snapshot.json` are retained with the run;
all 125 compared files match its exact tested image. Watchman-rs was not
requested.

## Live extended attributes — 2026-10-26

Final comparison: `python3 scripts/parity.py` completed with **514 passing /
70 failing leaf checks**, zero skips/incomplete. Evidence:
`parity-results/run-8sgwffrc/{report.json,report.md,events.jsonl,runner.log}`.
All 24 new local/SSH `TestLiveXattrs` cases pass. Both existing failures
(`xattrs=true` and `xattrignorenot`) are resolved, with no new failing check.
Remaining groups: configuration 21, terminal 6, moves 42, unsafe fastcheck 1.

Selected xattrs participate in scans, property comparison, copying,
property-only updates, conflicts, direction overrides and archive reloads.
Tests include binary/empty/large values, directory subtrees, attribute removal,
ignored destination attributes, native profile defaults, explicit POSIX ACL
xattrs, read-only staging, followed targets, merges and permission-failure
retries. Source-derived namespace-marker cases also retain the pinned C-stub
quirk and its restart/recovery behavior; initial mismatch events are retained
as `namespace-initial-mismatch.jsonl` and `namespace-restart-mismatch.jsonl`.
The earlier `run-jf8ajxia/` comparison (510/70) predates these final cases and
does not qualify the final namespace/archive behavior.

SQLite schema 1 upgrades transactionally to schema 2 without discarding
existing entries. A unit regression loads old entries, saves xattrs and
reopens the archive. Other units cover raw name bytes, namespace filters and
concurrent source/destination attribute changes that must preserve the old
destination. SSH protocol 0.3.0 carries attribute values and approved filters;
older peers fail negotiation. Pkl bindings were regenerated after updating
attribute-name descriptions and initial ignore rules.

Final affected xattr/scan/propagation/state/replica/server/session race tests,
the full host unit suite, six Python tests, vet and diff checks pass. The host
suite records the same four optional SSH/Watchman service skips. Required
Docker comparisons use real SSH without skips. Logs and
`verification-snapshot.json` are retained with the final report; all 120
compared files match the exact tested image. Watchman-rs was not requested;
successful privileged namespace writes and non-Linux native ACLs are not
established by this lane.

## Immutable paths and destructive metadata checks — 2026-10-26

Final comparison: `python3 scripts/parity.py` completed with **488 passing /
72 failing leaf checks**, zero skips/incomplete. Evidence:
`parity-results/run-qhot5i8p/{report.json,report.md,events.jsonl,runner.log}`.
Both existing `immutable`/`immutablenot` failures are resolved. All 22 new
local/SSH `TestImmutablePaths` cases pass, with no new failure. Remaining:
configuration 23, terminal 6, moves 42, unsafe fastcheck 1.

Detection skips hashing existing archived children of a matching directory,
including child subtrees and symlinks. It still detects additions/deletions,
honors a parent-directory override and directly selected file paths, and
retains archive versions for subsequent normal scans. Before destructive
propagation, approved snapshots retain archived content, targets, types and
synchronized properties. Permission masks travel with local/SSH snapshots;
revalidation checks selected permissions and ownership. Tests reject changed
permissions, selected timestamps, symlink targets, types and child subtrees,
while allowing unsynchronized timestamps and source-compatible one-second
rounding differences. A unit regression counts hashes and verifies that
skipped versions do not refresh the archive.

Final affected scan/propagation/session/replica race tests, the full host unit
suite, `go vet ./...` and `git diff --check` pass. The host unit suite records
the same four optional SSH/Watchman service skips; required Docker comparisons
use real SSH without skips. Logs and `verification-snapshot.json` are retained
with the final report; all 115 compared files match the tested image.
Intermediate runs `run-sgxdmdfp/` (480/72) and `run-oqutitlp/` (486/72)
precede the final metadata/timestamp-boundary cases and do not qualify the
final source. Watchman-rs was not requested.

## Unicode and Latin-1 comparison — 2026-10-26

`python3 scripts/parity.py` completed with **464 passing / 74 failing leaf
checks**, zero skips/incomplete. Evidence:
`parity-results/run-hwa_rz5u/{report.json,report.md,events.jsonl,runner.log}`.
Both existing `unicode-casefold-false` failures are resolved. All 24 new
`TestUnicodeFilenames` local/SSH checks pass; no new failure was introduced.
Remaining groups: configuration 25, terminal 6, moves 42, unsafe fastcheck 1.

Settings now carry `unicode=false` through scans, archive spelling migration,
reconciliation, scoped paths and patterns. Unicode folding/composition uses
the hash-pinned v2.53.8 tables rather than Go's Unicode version. Patterns
operate on bytes. The port's versioned SSH codec preserves invalid UTF-8
filenames, raw symlink targets and literal reserved-prefix strings. Tests
include archive reloads and temporary names crossing a multibyte boundary.
This Linux lane does not establish macOS Unicode-sensitive behavior or full
regexp-language equivalence.

Affected core/pattern/scan/replica/server/session race tests, the full host
unit suite, six Python tests, `go vet ./...`, generated-table reproduction
and `git diff --check` pass. The host suite records four optional service-test
skips (`TestSSHSync` and three Watchman tests); these are not parity passes.
Docker comparisons use real SSH with no skips. Validation logs and
`verification-snapshot.json` are retained in the run directory; all 112
production/unit/harness files compared byte-for-byte with the tested image.
Watchman-rs was not requested.

## Preference defaults and validation — 2026-10-26

Final slice comparison: `python3 scripts/parity.py` produced **438 passing /
76 failing leaf checks**, zero skipped/incomplete. Evidence:
`parity-results/run-vqtjlbeg/{report.json,report.md,events.jsonl,runner.log}`.
All 16 time-direction, eight FAT profile/CLI and two size-limit node-type
checks pass through the real local/SSH CLIs. Ten existing failures are
resolved relative to `run-q050e3_h/`: FAT (three), boolean-looking cancellation
selectors (three), zero size threshold (one), invalid repeat (one), and
atomic-directory `force newer` (two). No new failure remains. Remaining:
configuration 27, terminal 6, moves 42, unsafe fastcheck 1.

FAT defaults are Pkl expressions rather than post-load value guesses, so an
explicit profile `false` is preserved. CLI FAT values are supplied before
Pkl evaluation; profiles without a file use the same derived defaults before
CLI overrides. Bindings were regenerated with Pkl 0.32.1 and pkl.golang
0.14.0; the generated types are unchanged because only defaults changed.
Host session/preferences/reconciliation/CLI race tests, `go vet ./...` and
`git diff --check` passed. Logs and source/image fingerprints are retained
with the final run. No optional Watchman-rs qualification is claimed.

### Configuration consumer trace

The 35 pre-slice configuration failures are enumerated by exact test name in
`run-q050e3_h/report.json`; the current 27 are in `run-vqtjlbeg/report.json`.
Shared path: `internal/cli/cli.go` registers/canonicalizes flags;
`prefs.LoadProfile` evaluates the native Pkl profile then `ApplyCLI` appends
lists/overrides scalars via generated property tags; `session.Load` builds
scanner, reconciler and propagation settings. The table traces each failed
preference beyond accepting its input. Missing consumers remain unfinished.

| Preferences | Actual consumer and current result |
| --- | --- |
| `fat` | Pkl derived defaults and `prefs.LoadProfile`, then normal settings consumers; fixed and verified. |
| `nodeletion`, `noupdate`, `nocreation` | `recon.ValidateOptions` and `shouldCancel`; root selection validated before scanning, fixed. |
| `maxsizethreshold` | `recon.shouldCancel`; property lengths replace raw filesystem directory sizes, fixed. |
| `repeat` | CLI `daemon.ParseRepeat` then scheduler; invalid-value exit fixed. |
| `unicode` / `ignorecase` | Settings carry Unicode/Latin-1 mode through scans, reconciliation, scoped paths and patterns; pinned normalization and filename composition are verified by the Unicode slice above. |
| `immutable`, `immutablenot` | Compiled settings reach update detection; existing archived children retain their versions without hashing, with parent overrides, scoped paths and destructive revalidation verified above. |
| `xattrs`, `xattrignore`, `xattrignorenot` | Compiled namespace filters reach scans, comparison, property writes, revalidation, SQLite and SSH; live behavior is verified above. Backup attribute preservation remains a separate path. |
| `batch`, `dumbtty`, `silent` | Settings and session report/confirmation paths consume them; required exit/listing behaviors still differ. |
| `contactquietly` | Session contacting banner is restricted to remote roots; the local explicit-false check still fails. |
| `debug`, `debugtimes`, `timers` | `trace.Logger` filters/timestamps real scan, reconciliation and copy diagnostics and measures scan/propagation phases; local/SSH qualifiers, suppression, timing and channel behavior are verified above. |
| `log`, `logfile` | Process-owned `trace.Logger` records startup/actions/summaries and rotates on SIGUSR1; local/SSH lifecycles and rotation/error regressions are verified by the logging slice above. |
| `sortbysize`, `sortfirst`, `sortlast`, `sortnewfirst` | Loaded fields have no listing-order consumer; reconciliation currently supplies its own fixed order. |
| `rootalias`, `showarchive`, `clientHostName` | Loaded fields have no archive-name/alias consumer. |
| `addversionno` | SSH appends the shared client application's `X.Y` suffix; versioned/unsuffixed selection and missing-server failure are verified by the SSH launch slice above. |
| `sshargs` | SSH uses source space/backslash tokenization with literal quotes; escaped-space success and quoted-option failures are verified through real OpenSSH above. |

The two other upstream failures are now resolved: both atomic-directory
`force newer` cases pass. The separate unsafe-fastcheck check and move groups
remain unfinished; passing reference-only selftests do not resolve them.

## Interrupted-transfer recovery — 2026-10-26

`python3 scripts/parity.py` after the final production change produced **402
passing / 86 failing leaf checks**, zero skipped or incomplete. Evidence:
`parity-results/run-q050e3_h/{report.json,report.md,events.jsonl,runner.log}`;
`verification-snapshot.json` records source/harness/unit fingerprints and the
tested image ID. Same pinned reference, disposable state, unprivileged Linux
and real loopback SSH as the baseline; Watchman-rs was not requested.

Exactly `TestExternalCopyResume/ssh/port` and `TestBuiltinCopyResume/ssh/port`
are resolved relative to the merge slice. Their reference cases and local
external-program bypass also pass. All other failures are unchanged:
configuration 35, terminal 6, moves 42, other upstream 2, unsafe fastcheck 1.
The earlier recovery comparison (`run-6loz186e/`) has the same counts; the
final comparison additionally includes collision-free long-basename staging.

Affected propagation/replica/server/session race tests pass, including exact
offset reuse, complete-file reuse, invalid/short prefixes, interrupted writes,
wrong append lengths, symlinks and long names. A further host-only regression
added after the parity build proves a zero-exit external program with correct
length but wrong bytes cannot replace the destination, and a built-in retry
recovers that corrupt staging file (`prop-final-race.log`); production and
parity harness sources did not change. The broader race suite passed before
the final name-hash adjustment and explicitly recorded the same four optional
host SSH/Watchman skips as above; affected packages were rerun after it.
Logs are retained in the final evidence directory. `go vet ./...` and
`git diff --check` passed. No universal transport-failure or cross-version
staging/wire compatibility claim is made.

## Merge-command integration — 2026-10-26

Final slice comparison: `python3 scripts/parity.py` produced **400 passing /
88 failing leaf checks**, zero skipped or incomplete. Evidence:
`parity-results/run-wk7s1g7o/{report.json,report.md,events.jsonl,runner.log}`.
`verification-snapshot.json` records production, unit-test and harness content
fingerprints and the tested image ID, including the then-uncommitted changes.
The same unprivileged Linux/loopback-SSH environment and pinned reference were
used as for the refreshed baseline. Watchman-rs was not requested.

All 30 new source-derived local/SSH merge checks pass, including nonzero exits,
in-place edits, output selection, required archive lookup, writable stash edits,
batch/path substitution, retained diagnostics and restart behavior. All eight
reference/port PTY merge cases pass (reject, no confirmation, accept `y`/`g`).
Existing configuration merge and SSH `rpc-merge` also pass. The four resolved
baseline failures are configuration merge, both port confirmation cases and
SSH `rpc-merge`. Remaining failures: configuration 35, recovery 2, terminal 6,
moves 42, other upstream 2, unsafe fastcheck 1. No new failure remains.

The first development comparison (`run-2xx8oca3/`) exposed the writable archive
stash side effect. The next (`run-rny7in1c/`) exposed diagnostic files retained
after upstream assertions. Both red results are retained; the final implementation
matches those observations without masking the tree or restart differences.

Validation: `go build ./cmd/unison`, affected session/replica/CLI race tests,
`go vet ./internal/session ./internal/replica ./internal/cli`, and
`git diff --check` pass. The broader internal/CLI race suite also passed before
the final temporary-file adjustment; the affected packages were rerun afterward.
Host logs are retained alongside the final report. Explicit optional service
probes report four host skips (`TestSSHSync`, `TestWatchmanBackend`,
`TestWatchmanDirectoryAndLinkEvents`, `TestDaemonWatchmanBackend`); these are
not integration passes. The Docker comparison ran real SSH without skips.

`test/parity/`: one scenario corpus (`corpus_test.go`), two runners in
`harness.go`. Each scenario builds independent trees for ref and Go
binaries, applies identical edits, runs both with `-batch -ui text
-dumbtty`, then compares: exit codes (exact), reconcile decision lines
(normalized to `<arrow> <last-token>`; `=`→`-` in arrows; left AND
right status columns may be multi-word, e.g. "new file", and are
dropped; corpus paths may not contain spaces), and resulting trees
(`type|mode|content/target` per path). `@A`/`@B` flag tokens expand to
the per-binary root path. Missing reference binary FAILS (no skips).

`Step.SnapMtime` (added 2026-10-16): lists paths whose mtime (unix
seconds) is appended to their snapshot entry — for `-times` checks.
Always pair with `FileOp.Mtime` so compared mtimes are deterministic.

## PR #33 backup review fixes — 2026-10-23

Both review regressions were reproduced before the fix. Backup copies now
preserve extended attributes on files, directories and links without following
links. Attribute-copy errors fail the backup and clean up its incomplete copy;
a filesystem that does not support attributes can still back up plain files.
Backup naming subdirectories use the backup location's permissions instead of
`0777`, matching the reference with a `0755` replica root and umask `002`.

Local validation used Go 1.26.6 on Linux and the pinned upstream 2.53.8
executable. The replica/session/server race suites passed, all 16 selected
upstream backup/link scenarios passed under umask `002`, and direct CLI probes
confirmed that the backup retains an existing `user.test` attribute and creates
backup naming directories as `0755`. New regression tests cover local/central
directory and file attributes (including empty and binary values), plus nested
backup directory permissions and rotation in a subprocess with umask `002`.
`TestBackupXattrParity` also passed through both real CLIs, comparing existing
attributes on the old-version backups after overwrites in both directions.
This focused validation does not resolve or re-run the full port's recorded
92 failures. GitHub Actions is supplementary evidence, not a prerequisite for
advancing authorized tickets; see the repository's `AGENTS.md`.

## Watchman-rs qualification — 2026-10-23

Built the supplied clean `/home/user/watchman-rs` checkout at
`7205acf8b1292222be719673d8a09800437d8ffb` with
`mise exec -- cargo build --locked --workspace`. The optional parity lane
also builds `watchman` with locked dependencies inside Rust 1.99.0/Bookworm
and runs it unprivileged in a derived parity image; host binaries and their
newer glibc requirements are not mounted into Bookworm.

Real integration initially failed: watchman-rs's `-j -p` request CLI waits
for stdin EOF and buffers persistent responses, so the previous backend
timed out waiting for its subscription acknowledgement. With an explicit
`WATCHMAN_SOCK`, the backend now subscribes over the Unix socket directly.
`watch-project` still uses the selected CLI. The old streaming-CLI path is
retained when no socket is selected. Socket reconnection, stale notices,
buffered events, process/connection cleanup and CLI startup errors are covered
by race-enabled regressions.

Qualification commands:

```sh
python3 scripts/parity.py --watchman-src /home/user/watchman-rs
PATH=/home/user/watchman-rs/target/debug:$PATH WATCHMAN_SOCK=<isolated-socket> \
  go test -race -count=3 -json ./internal/watch ./internal/daemon
python3 -m unittest discover -s scripts -p 'test_*.py'
go vet ./internal/watch ./internal/daemon ./test/parity
```

The native race run completed with **54 passing test events, no failures or
skips**, across three repetitions. This includes real Rust-daemon file,
directory/link and daemon synchronization tests, not only protocol mocks.
All four Python report self-checks passed, including rejection of missing,
failed and skipped required Watchman cases. Vet and `git diff --check` passed.

The parity lane requires these actual executable cases when `--watchman-src`
is supplied (the default run explicitly makes no Watchman-rs coverage claim):

- `TestPortDaemonConfig/watchman-rs/events`: directory/link creation and
  deletion must produce notifications through the real backend.
- `TestPortDaemonConfig/watchman-rs/event-driven-sync`: a running Go CLI with
  polling and periodic scans disabled must synchronize an edit, with final
  file contents/mode matching the live original's polling run.
- `TestPortDaemonConfig/watchman-rs/safety-rescan`: an mmap change must be
  recovered by the periodic scan and report `trigger=rescan`.

Evidence is retained locally under `parity-results/run-d6nsni8c/`: runner
reports, raw parity events, `watchman-build.log`,
`watchman-unit-events.jsonl`, and the pre-fix failing integration events.
The final full run completed with **362 passing / 92 failing leaf checks**,
zero skips/incomplete checks; all three requested Watchman-rs cases passed.
The command correctly exited 1 because the 92 existing failures remain.
Their exact names match `run-stb793wm/report.json`: no new or resolved
non-Watchman failures. The pre-fix Watchman lane (`run-he8zfmax`) failed all
three new cases (359 passing / 95 failing), demonstrating that the new
checks reject the incompatible CLI path rather than passing vacuously.
These gitignored artifacts are not uploaded by this change. Linux x86_64
only was exercised; the Rust project's own full test suite, macOS, Windows,
and a live upstream Watchman CLI fallback were not qualified in this run.
This lane tests the Go port's Watchman backend, not the separate
`unison-fsmonitor` helper in the Rust workspace.

## Earlier resumption — 2026-10-22

**Result: in progress, not a finished port.** The checkout was already current
with GitHub at `c496412ae5968d5279a5f1a787aa409db8417bb7`; work below is
uncommitted. Baseline remains upstream v2.53.8,
`36bdb88f96477d121d5d7b49a93fc5e316b6534c`.

Ran `python3 scripts/parity.py` against the live original and built Go CLI
in disposable Linux Docker containers, unprivileged with real loopback SSH.
Before changes: **315 passed / 132 failed**, no skips or incomplete checks
(`parity-results/run-ttograch/report.json`). After the final production change:
**359 passed / 92 failed**, no skips or incomplete checks. The command exited
1 as required; a complete run is not a passing run.

Final machine-produced report and all 92 failing leaf-check names/diagnostics:
[`../parity-results/run-stb793wm/report.md`](../parity-results/run-stb793wm/report.md)
and `parity-results/run-stb793wm/report.json`. Raw events and build diagnostics
are alongside them. These counts are runner leaf checks, not a claim that
359 independently inventoried contracts or all preference combinations passed.

C-XFER-3.1–3.4 implementation now reaches `Local.Backup` or the new SSH
`backup` operation through normal synchronization. All **32** source-derived
backup/link scenarios under `TestUpstreamScenarios` and
`TestUpstreamSSHScenarios` passed, including local/central retention limits,
delete/recreate, current versions, duplicates, directory/type changes,
symlinks, prefix subdirectories, backup exclusion and legacy translation.
Added selection/`backupnot` and deprecated `backups` cases. Live execution
revealed upstream's two-local-root legacy-translation failure; its assertion
now explicitly preserves that source behavior instead of assuming success.
Current-version copies are made after successful synchronization and before
the associated archive writes. Backup failure prevents destructive propagation;
incomplete newly created copies are cleaned up.

Additional validation:

- Current `internal/` tree, mounted read-only into the toolchain image:
  `go test -count=1 -race -json ./internal/...`: **169 passing test events**,
  zero failures, four explicitly skipped tests (OpenSSH service unavailable
  in this separate unit container; three optional Watchman integrations).
  Counts include parent events. Actual OpenSSH synchronization was exercised
  by the full parity container, not inferred from these skipped unit checks.
  `unit-events.jsonl` and `unit-errors.log` are saved beside the final report.
- New `TestBackupFailurePreventsOverwrite`,
  `TestBackupCurrentDoesNotStashUnresolvedConflict`, and replica backup
  retention, duplicate, symlink, parent-type-change and copy-failure cleanup
  tests executed successfully. `go test -count=1 ./internal/replica
  ./internal/server ./internal/session -run Backup` exited 0.
- `python3 -m unittest discover -s scripts -p 'test_*.py'`: 3 passed.
  `TestComparatorSensitivity` and `TestReferenceSelftest` passed in the
  final differential run. The original failing backup scenarios provide
  observed evidence that missing backup behavior is detected.
- `go vet ./internal/replica ./internal/server ./internal/session` and
  `git diff --check` exited 0. Host-side race tests also reproduced the
  existing unreadable-root regression failures; they are not relabeled
  passes. See `host-unit-events.jsonl`; the unprivileged container's
  complete session package passed.

`verification-snapshot.json` records production, harness and unit-test content
fingerprints and the immutable tested image ID. Reports are gitignored local
artifacts, not committed CI evidence. This was a separate verification pass
by the same agent, not independent-agent verification.

Outstanding failing groups: configuration semantics/output (36 checks),
external/builtin interrupted-copy recovery (2), terminal colors/diff/profile/
merge interactions (8), local/SSH move optimization (42), other upstream
scenarios including merges (3), and unsafe fast-check behavior (1).
The exact cases remain in the report without weakened assertions. GUI,
socket transport and cross-implementation archives/wire formats were not
tested; Watchman and other platforms remain unverified in this session.
CONTRACTS §8 deviations still await user approval, and source-surface inventory
closure remains open. Next: C-XFER-4 merge-command integration, using the
existing failing local/SSH/text-UI checks.

## Earlier review validation — 2026-10-17

The final reviewed source at `5f82220be4b8dbf83cfb7bb805b5539e09ae3dd8` passed `go test -count=1 -race -json ./...` and `go vet ./...`: 207 passing test events (including parents), no failures, and four explicitly skipped OpenSSH service tests. All 41 local reference scenarios passed. Both fsnotify and real Watchman 4.9.0 integration tests executed. The actual remote client/server subprocess protocol regression passed; this does not establish authentication through OpenSSH.

All 31 extra review scenarios also matched the reference exit-code sequences and final destination trees. See [REVIEW_FIXES.md](REVIEW_FIXES.md) for the per-issue PR/test index, raw runner output, remaining gaps and the distinction between current and historical SSH results. The milestone remains **partly proven** as a complete port.

## Earlier baseline results

`go test ./test/parity/` — 2026-10-16, **30/30 corpus + 3/3 SSH PASS**
(all previously recorded FAILs in MISMATCHES.md were fixed; see its
RESOLVED section). Compared exit code + decision arrows +
final trees (incl. mtimes where `SnapMtime` is set) for both binaries
on every step. Failures are documented verbatim in
`test/parity/MISMATCHES.md` — they are real port gaps, not comparator
artifacts. Two comparator bugs were fixed while adding these
scenarios: the decision regex now tolerates multi-word *left* status
words ("new file <=?=> n" was previously dropped), and it now matches
leftward arrows (`<----`, `<====`, `<-?--`, `<=?==` end without `>`)
plus blank left-status columns — before, every b→a decision line was
silently dropped on both sides, so `update-b→a` et al. compared trees
only.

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
| C-DET-10 | path-subdir-scope (edit+delete outside `-path` untouched) | PASS |
| C-DET-10 | path-deep-subdir (`-path d/e` vs sibling `d/g`) | PASS |
| C-DET-9, C-PAT-1 | ignorenot-rescue (incl. no rescue under ignored parent) | PASS |
| C-DET-5 | fastcheck-off-refingerprint (stealth edit caught, same-content not propagated) | PASS |
| C-META-2 | times-propagates-mtime (content + props-only mtime, `SnapMtime`) | PASS |
| C-META-1 | perms-zero-mask (`-perms 0`, chmod not propagated) | PASS |
| C-META-1 | dontchmod-requires-perms0 (ref: fatal exit 3) | PASS (rerun 2026-10-17) |
| C-REC-19 | maxsizethreshold-demote (`<=?=>`, exit 1) | PASS |
| C-REC-19 | nodeletion-b (`-nodeletion @B`, exit 1) | PASS |
| C-REC-19 | noupdate-b (blocks update AND delete) | PASS (rerun 2026-10-17) |
| C-REC-19 | nocreation-b (`-nocreation @B`, exit 1) | PASS |
| C-DET-7 | links-false-ignored (ref: silent ignore, exit 0) | PASS (rerun 2026-10-17) |
| C-DET-7 | follow-symlink (ref: syncs target as file) | PASS (rerun 2026-10-17) |
| C-DET-8, C-REC-6 | dir-perm-change (`props ----> d`) | PASS |
| C-REC-17 | force-b (`-force @B`) | PASS |
| C-REC-17 | prefer-root-b (`-prefer @B`) | PASS |
| C-XFER-3 | copyonconflict-prefer (`f (conflict_on_<date>)` on loser) | PASS (rerun 2026-10-17) |

## SSH corpus (`TestSSHCorpus`, `ssh_test.go`)

`go test ./test/parity/ -run TestSSHCorpus` — 2026-10-16, 3 PASS / 0
FAIL. Root B is `ssh://localhost<abs>` for BOTH binaries: the reference
speaks its native protocol to its own `-server`; the port speaks the
JSON wire protocol (`internal/replica`) to its own `-server`. Compared:
exit codes, decision arrows, resulting trees — identical end-to-end
behaviour, not wire bytes. Skips (not fails) if
`ssh -o BatchMode=yes localhost true` is unavailable.

| Contract ID | Test | Result |
|---|---|---|
| C-XFER-2 | ssh-create-one-file (push a→b + no-op step) | PASS |
| C-XFER-2 | ssh-pull-update (edit on remote side, pull b→a) | PASS |
| C-XFER-2 | ssh-subdir-and-delete (deep create + delete over ssh) | PASS |

Root syntax: upstream `ssh://host/path` is home-relative and
`ssh://host//path` is absolute; the port treats `ssh://host/path` as
absolute directly (and accepts `//`). The harness maps each binary's
URI form to the same absolute rb (ref `ssh://localhost//<abs rb1>`,
go `ssh://localhost<abs rb2>`). Loopback
setup used here: ed25519 key in `~/.ssh/authorized_keys`,
`ssh-keyscan localhost` → `known_hosts`.

## Daemon & statistics (new functionality — no reference equivalent)

The daemon has no upstream counterpart to compare against (upstream
`-repeat` sleeps/loops in-process with the optional unison-fsmonitor;
there is no stats DB). It is therefore validated by its own contract,
not parity scenarios.

- `-repeat` maps to `internal/daemon.Loop`: an immediate startup sync,
  then serialized `session.Run` cycles triggered by fsnotify/watchman
  notifications (200 ms debounce coalescing; `Stale` ⇒ immediate
  rescan), the `repeat` poll interval (`N` / `watch+N` seconds;
  `watch` alone = events only), and the `watchScanInterval` safety
  rescan (armed only while a watcher is active). Events only schedule
  scans — never authorize ops (plan §6).
- New prefs (CONTRACTS D-7): `daemon` (bool; activates the loop on its
  own), `watchBackend` = `"fsnotify"` (default) | `"watchman"` |
  `"none"` (polling only), `watchScanInterval` seconds (default 300,
  0 = off). CLI accepts lowercase spellings (`-daemon`,
  `-watchbackend`, `-watchscaninterval`); camelCase aliases kept per
  C-CLI-9. `ssh://` roots are never watched (poll only).
- SIGINT/SIGTERM cancels via `signal.NotifyContext`; the daemon
  returns the last completed run's exit code. A run interrupted by
  shutdown is not counted.
- Statistics: `runs` (ts, duration_ms, files, bytes, conflicts,
  errors, exit_code) + `ops` (ts, action, path, direction, bytes,
  status ok|skip|fail) tables in the per-root-pair archive DB;
  verified with sqlite3 — e.g. `copy|newfile.txt|---->|12|ok` plus a
  `runs` row per completed cycle. Runs that abort before propagation
  (fatal scan/reconcile errors, confirmbigdel abort) write no `runs`
  row — only completed syncs are logged.
- Evidence: `go test ./internal/daemon/ -count=1` 2026-10-16 — 6/6
  PASS (watch-driven <15 s vs 1 h poll, poll-only `repeat=1`,
  watchman end-to-end, `runs`/`ops` sqlite assertions, debounce +
  Stale unit test, `ParseRepeat`); `-race -count=3` clean; parity
  corpus still green. Binary-level checks: `-daemon`, `-repeat 1`,
  `-repeat watch`, `-watchscaninterval 2` (rescan triggers observed),
  `-watchbackend none`, `.pkl` profile `daemon = true`, SIGTERM
  shutdown, ssh:// root watch-skip log line.

## Preference inventory (v2.53.8, extracted from source)

86 user prefs + 6 CLI-only + pseudo prefs — see CONTRACTS.md §10 and
`pkl/Unison.pkl` (every user-facing pref is in the schema; aliases and
removed prefs handled in `internal/cli/flagdefs.go`).

## Known intentional differences (pending user approval)

- Native profiles use Pkl. The compatibility CLI also reads Unison `.prf`
  profiles; default creation and same-name suffix precedence favor Pkl
  ([D-1](CONTRACTS.md#8-intentional-differences-approved-by-plan-pending-user-sign-off)).
- Archive is one SQLite DB per profile (WAL), not marshalled `ar*` files.
- Content fingerprint is SHA-256, not MD5 (archive-internal; not observable).
- New statistics output (SQLite-backed) has no reference equivalent.
- Socket listener UI ("Unison server" accept loop) replaced by SSH-spawned
  server mode only.
- Remote wire protocol is an encoding/gob stream (`internal/replica/wire.go`)
  with chunked binary file transfer (256 KiB frames); not the reference's
  marshalled protocol. Behaviour over SSH is parity-tested, bytes are not.
- `ssh://host/path` addresses the absolute remote path (upstream:
  home-relative; `//path` = absolute — also accepted here).
- `rsync` fast path applies only when both roots are local; remote
  transfers stream through the protocol.

## Review regression evidence

**R01** — TestDirectoryDeletionConflictsWithDescendantChanges (both directions, edits and creations), TestAtomicDirectoryConflictsOnIndependentChildEdits, TestSubtreeConflicts (three live reference scenarios). `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R02** — TestUnreadableRootPreservesReplicaAndArchive with confirmbigdel both enabled and disabled, plus recovery after permissions return. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R03** — TestTransferRejectsSourceChangedDuringRead verifies rejection, destination preservation and recovery; complete local/session/parity suite covers rsync and subtree copying. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R04** — TestDestinationChangesAfterScanArePreserved covers same-length/restored-mtime file edits and edits inside a recursively deleted directory. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R05** — TestMetadataPropagationPreservesConcurrentContent injects edits before and during SetProps and checks content survival plus conflict detection on the next run. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R06** — TestWriteTempRejectsPredictableSymlinkAndKeepsConcurrentCopies and TestServerWriteTempsAreExclusive verify outside-file preservation and independent in-flight transfers. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R07** — TestDeleteUnderUsesLiteralCaseSensitivePaths and TestDeletingWildcardDirectoryPreservesSiblingHistory cover literal prefixes and a deletion/resurrection sequence. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R08** — TestLoadRejectsPathsOutsideRoots and TestTreeRejectsEscapingSubpaths cover parent components, absolute paths, NUL bytes and absence of archive side effects. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R09** — TestInvalidRootPreferencesFailBeforeSynchronization exercises unmatched and ambiguous values for ten preferences and valid force/prefer roots. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R10** — TestEarlyStreamCloseReleasesConnection exercises unread buffered data, a subsequent request and idempotent connection Close without requiring an SSH service. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R11** — TestReversedRootsPreserveDeletionHistory covers reversed runs and reuse of a legacy reverse-order archive, with subsequent repeat runs. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R12** — TestForcedUnchangedSourceUsesActualSnapshot covers forced creation removal, restoration after modification/deletion/chmod, and a subsequent fastcheck=false content edit. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R13** — TestIgnoredParentPreservesDescendantHistory verifies ignore, one-sided edit and unignore without a false conflict. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R14** — TestTypeReplacementsPropagateAndRemainStable covers six type transitions and full-scan repeats; TestFailedDirectoryReplacementPreservesOldDestination injects a failed child transfer. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R15** — TestAbsentRequestedPathsCanBeCreatedAndDeleted covers files/directories and out-of-scope preservation; TestMissingRootStillFails preserves the root-loss guard. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R16** — TestCaseInsensitiveReplicaNames, conflict/collision/subtree/scoped-path regressions and TestCaseInsensitivePaths live reference scenarios cover edits, deletion, case-only rename and filename preservation. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R17** — TestContentReplacementPreservesUnsyncedPermissionBits covers perms=0 and execute-only masks during content replacement. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R18** — TestSetPropsPreservesUnixSpecialBitsAfterOwnership checks sticky directories, setuid files and setgid files with owner/group synchronization enabled. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R19** — TestReadonlyDirectoriesFinalizeAfterChildren covers nested 0555 directories with times=true, stable repeat synchronization and subsequent deletion. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R20** — TestFollowedDestinationUpdatesTargetAndPreservesLink, TestFollowedExternalDirectoryCanBeCopied, wire target round-trip, and TestFollowedDestination live reference parity. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R21** — TestRegularFileRootsConflict and TestRegularFileRootsSynchronizeAndTrackDeletion cover conflicts, initial missing destination, no-op repeat, reverse edit and deletion; missing directory-root regression still passes. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R22** — TestInterruptedTransferTempsNeverSynchronize covers incomplete file and directory transfers while confirming ordinary data still propagates. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R23** — TestFSNotifyRecreatedDirectoryRetainsCoverage waits for re-registration and verifies a new child event after remove/recreate. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R24** — TestWatchmanStartupReportsWatchProjectFailure, TestWatchmanStartupReportsSubscriptionFailure and TestWatchmanStartupPreservesBufferedEvents run a deterministic fake CLI through real subprocess pipes. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R25** — TestWatchmanFreshInstanceAndWarningsRequireRescan and TestWatchmanProtocolErrorReconnects cover empty recrawls and errors on a live stream; real Watchman 4.9.0 watcher and daemon integration also executed. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R26** — TestWatchmanSubscriptionIncludesDirectoriesAndLinks checks actual outbound query semantics and relative roots; TestWatchmanDirectoryAndLinkEvents executes real Watchman creation/deletion notifications for empty directories and dangling links. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R27** — TestConcurrentSSHStderrDiagnostics runs simultaneous writes/reads under the race detector and checks the bounded trailing-data contract. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R28** — TestIntegerLiteralsReachProfileUnchanged and TestIntegerPreferenceLiterals validate accepted/rejected forms and five live reference permission-mask scenarios. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R29** — TestWireErrorsSupportFilesystemPredicates and TestStdioRemoteProtocol run the actual client/server through process pipes, covering chunked transfers, staged directory creation, remote followed targets and ENOENT. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R30** — TestRawSymlinkRootSelectorsRemainEffective covers force plus global/partial noupdate through aliased root arguments. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.

**R31** — TestDuplicateOrderedArchivesFailBeforeChangingFiles verifies fatal detection, unchanged destination and preservation of both databases; single-archive reuse remains covered by R11. `go test -count=1 -race -json ./...` and `go vet ./...` PASS. Service availability for each earlier slice was conditional; the final executed/skip summary is above.
