# Upstream test coverage

Run `python3 scripts/parity.py` from the repository root. Docker supplies the
pinned upstream engine, Go, Pkl, tui-test, rsync, ACL tools, and loopback SSH.
The `parity` and `replica` users have different UIDs for ownership tests.
Pkl's schema package is cached during the build; execution needs no network.
The runner saves failures as well as passing results under `parity-results/`.
A failed parity check is evidence of a difference, not permission to remove
the check or change its expected result.

## What upstream runs

Upstream v2.53.8's [Makefile](https://github.com/bcpierce00/unison/blob/v2.53.8/Makefile#L31)
runs `unison -ui text -selftest`. The implementation is
[src/test.ml](https://github.com/bcpierce00/unison/blob/v2.53.8/src/test.ml).
It builds filesystem fixtures, synchronizes them, and checks replicas and
backups against explicit expected trees. Preferences reset between test cases.
The suite includes conditional tests for local roots, remote roots, symlinks,
and experimental move detection.

Upstream's [CI workflow](https://github.com/bcpierce00/unison/blob/v2.53.8/.github/workflows/CI.yml)
runs local and remote tests across operating systems and OCaml versions.
It exercises socket RPC, including Unix sockets, and tests old/new executable
combinations. Its compiler matrix belongs to the OCaml implementation.

## Tests in this port

| Upstream case or method | Test here | Observable checks |
| --- | --- | --- |
| `make test` / built-in suite | `TestReferenceSelftest`, `TestReferenceSSHSelftest` | Upstream's real suite passes locally and over SSH |
| Native `-selftest` | `TestNativeSelftest`, `TestSelftestStartup` | Shared propagation/backup/link/unsafe-fastcheck/move/RPC fixtures run without profile/Pkl evaluation; startup precedence, false behavior and refusal guards are compared with Source; progress/corpus are native |
| Propagation 1.1–1.5 | `TestUpstreamScenarios/propagation-threads-*` | Bidirectional tree union at thread limits 0, 1, 5, 6, 7 |
| Atomic directories 1 and 2 | `atomic-directories-*` | Whole-directory selection using deterministic directory times; conflicting children remain separate |
| Backups 1–4, 2a | `backups-1-*` through `backups-4-*`, `backups-2a-*` | Delete/recreate, remote backup location, current-version backup, exclusion of backup files from sync |
| Backup limits | `backup-retention-*` | Six distinct versions, retained content and pruning for local/central limits 1 and 3 |
| Backups 5, links 1 | `backups-5-directories`, `links-1-directories-and-links` | Directory edits, deletion, type replacement, and backup content |
| Backups 6 | `backups-6-prefix-suffix` | Explicit backup paths and contents with `$VERSION` substitution |
| Links 2 | `links-2-dangling-follow` | A dangling followed link does not create a target |
| Unsafe fast check 1 | `TestUpstreamUnsafeFastcheck`, `TestUpstreamSSHUnsafeFastcheck` | Same-size first-sync files remain distinct; size-changing and same-size edits and unilateral creation propagate |
| Moves/renames 1–5 | `TestUpstreamMoves`, `TestUpstreamSSHMoves` | Rename, move, multi-rename, overwrite, forced reversion, file/directory conflicts, non-renames; exact decision/move counts and selected file identities |
| RPC update props, replace archive, mkdir/setDirProp, merge | `TestUpstreamSSHScenarios/rpc-*` | Remote metadata changes, deletion, directory permissions, explicit merged contents |
| RPC transfer append | `rpc-transfer-append`, `TestBuiltinCopyResume` | Large transfer and reuse of a verified 1 MiB + 1 prefix after a failed copy program |
| Copy program options | `TestExternalCopyResume` | Injected partial-copy failure, `copyprogrest` invocation and correct final content; local transfers bypass external programs |
| Local/remote execution | Local and SSH versions of the adapted cases | Each executable speaks its own protocol with its own server |
| Loaded archive diagnostics (`update.ml:842-865,2740-2758`) | `TestArchiveDumpLifecycle` | Per-root local/SSH state, pre-scan history, continued sync, overrides, failures/recovery; diagnostic formats differ |
| Physical roots (`fspath.ml:263-304`) and root updates | `TestDirectoryRootLifecycle` | Empty/content root creation, permission masks, absent/lost roots, guarded deletion, physical symlink parents, invalid/inaccessible ancestors and property conflicts, locally and over SSH |
| File preference actions (`ubase/prefs.ml:369-524`) | `TestPreferenceFileActions`, `TestPreferenceFileStartup` | Source-style fragment syntax and nesting, ordering, Pkl setting preservation, validation, startup priority, roots and actual local/SSH synchronization |
| Unison profile loading | `TestPRFProfileLoading` | Default, named and exact-file selection, the interactive chooser, nested preference files and malformed-profile rejection |
| Reconciliation listing | `TestNewFileDisplay` | A file created on either replica is labeled `new file` on its side of the arrow and copied to its peer, locally and over SSH |
| Text retries (`uitext.ml:1477-1489`, `update.ml:2646-2691`) | `TestFailedPathRetry` | Zero/bounded/negative attempts, full configured-path rescans, later additions, explicit path scope, intact source and absent destination after failures |
| Ownership identities (`props.ml:280-390`) | `TestIdentityNamespacesSSH`, `TestOwnershipSSH` | Named/default versus numeric selection, real different-UID/GID namespaces, file and directory copies, restart, ignored ownership and permission refusals; native migration/wire/zero-safety regressions supplement consumers |
| Archive leases (`lock.ml`, `update.ml:1205-1268,2738-2749,2865-2907`) | `TestArchiveLockLifecycle` | Local/SSH stale marker refusal, last boolean override, connection-only bypass, explicit override/removal and ordinary recovery; native regressions cover contention and failure/replacement cleanup |
| Public versus private CLI preferences | `TestRejectPrivateOptions` | Both executables reject 17 private/invented spellings with exit 2 before version output |
| CI | `.github/workflows/test.yml` | Go race tests on Ubuntu with Pkl 0.32.1; Docker parity on Ubuntu with a 75-minute job limit; retained reports on failure |

Adapted cases restart each executable at every synchronization. This also checks
archive persistence. Unlike upstream's in-process test API, the harness compares
exit codes, normalized decisions, and both replicas after each step. Independent
file assertions prevent two implementations with the same mistake from passing
those expectations. Central backup trees are compared separately. SSH servers
receive isolated state and backup directories through a temporary wrapper.
Move counts use completed move records in upstream's log and successful `move`
operations in the port's SQLite audit. A per-run watermark excludes older
operations, even when runs happen within the same timestamp second. Positive
move checks also require preserved file identity. All move fixtures remain on
one filesystem, so cross-device copy fallbacks do not enter these counts.

`TestNativeMoveMetadata` and its SSH counterpart additionally check root-only
directory properties, child-property propagation on the next sync, forced
reversion, file timestamps, selected-path parent permissions/xattrs, and the
reference's post-rename decomposed-name failure. Session regressions retain
identity/history across reversed roots, reject post-scan edits, distinguish
EXDEV fallback from permission errors, and retain relocated common history
after a property failure. Wire tests preserve typed EXDEV without interpreting
error text as an errno; actual cross-device filesystems are not exercised by
these fixtures.

The adapted upstream test files carry their original GPL-3.0-or-later attribution.
The license text is in [LICENSE.upstream](LICENSE.upstream).

## Config coverage

`TestPatternLanguage` and `TestSSHPatternLanguage` cover Source separators,
ASCII/nonbreaking whitespace, byte regex classes/escapes/collating elements,
newline/anchor behavior, bounded/large/nested/tagged counts and rejected Go
extensions. Associated preferences exercise fatal missing values, force/prefer
priority and all matching cancellation roots. Independent file assertions
cover ignored, copied and preserved files. Native tests also exercise concurrent
symbolic matcher caches. These checks do not establish every regex history or
resource limit.

`TestDefaultProfilePersistence` checks fallback-created profile permissions,
temporary CLI values, editing the created file, and selecting it after restart
with local/SSH roots. `TestDefaultProfileCreationErrors` checks creation before
root validation, unwritable state and explicitly naming a missing default.
Each engine uses its native configuration format; these checks do not claim
`.prf`/Pkl source compatibility.

`TestConfigInventory` checks the generated `prefs.Profile` fields against explicit
test inputs. It currently accounts for 102 properties: 98 shared CLI preferences,
the native Pkl `interactiveIgnore` backing property, and three port extensions.
`TestNativeProfileConfigParity` maps that backing property to equivalent
upstream ignore rules through native profiles locally and over SSH. Adding or
removing a profile field without updating the inputs fails this guard.

`TestMergeParity` derives command substitution, result selection, nonzero-exit
handling, unsupported output combinations and archive-stash behavior from
`src/files.ml:1071–1452`. Each case exercises both CLIs locally and over SSH,
then restarts without a merge command to check persistence. Real PTY tests
cover rejecting merge results, accepting with `y`/`g`, and disabling confirmation.
Session regressions additionally inject cancellation, concurrent edits and a
backup failure between replica replacements. These checks do not cover every
external command or filesystem fault.

`TestConfigParity` applies each shared option during archive creation, updates,
creation, deletion, permission changes, conflicting edits, and restart. Boolean
options receive both values; tri-state options receive true, false, and default.
List and direction preferences have explicit patterns and root selections.
`TestConfigSSHParity` also runs transport and copy options with a remote root.
Selected cases compare timestamps, xattrs, ACL attributes, decision order, and logs.
Output assertions also exercise debug modules and timestamps, timers, contact
messages, canonical root aliases and host names, and archive-name display.
Custom SSH and server commands write invocation evidence; versioned-command
tests check that the version-suffixed executable was actually selected.
`TestSSHServerCommandLanguage` checks configured command arguments, quoting,
shell conditions, whitespace and backslash processing, including failed setup
without replica changes. `TestSSHServerCommandArguments` captures the actual
SSH argv to verify host/option ordering and literal quote-token boundaries.
`TestSSHRootPaths` compares home-relative, absolute and bare-host root paths
through a stand-in for ssh that gives the server a fixture home directory, so
it needs no SSH service. `TestSSHDefaultServerCommand` and
`TestSSHReferenceServerIsRejected` are port-only: the command sent without
`servercmd`, and the refusal of a host that answers with the reference server.
An explicit backup directory differs from the environment's default location.
The harness unsets `UNISONBACKUPDIR` for that test because upstream gives the
environment priority over the `backupdir` preference.
Group and numeric-ID probes change a file to a supplementary group and compare
the resulting UID/GID metadata. The Docker user belongs to `nogroup` for this
fixture; local execution needs a supplementary group distinct from its primary group.
`TestOwnershipSSH` creates destination files as a second unprivileged user.
It checks distinct UIDs with ownership synchronization disabled and permission
failures when enabling ownership would require an unauthorized `chown`.
Both numeric and name-based identity modes are exercised.

`TestConfigBehavior` and its SSH counterpart check Unicode case folding, ignore
pattern case handling, archive-dependent deletion semantics, FAT defaults and
explicit overrides. `TestProfileParity` and `TestProfileSSHParity` load native
`.prf` and Pkl files. They verify list append behavior and CLI overrides for
direction and deletion protection.

`TestUnicodeFilenames` derives local/SSH cases from `case.ml`, `unicode.ml`
and the byte-oriented `ubase/rx.ml`: canonical-equivalent names, pinned
supplementary and sharp-s mappings, new-subtree composition, raw Latin-1
names and symlink targets, reserved wire-prefix literals, invalid Unicode,
normalized byte wildcards and long multibyte staging names. Restart steps
check that archives preserve the corresponding names and link targets.
The lane is Linux; it does not establish macOS Unicode-sensitive behavior.

`TestImmutablePaths` checks parent-directory matching, `immutablenot`, direct
file scopes, additions/deletions, archived symlink and subtree suppression,
archive reloads, preference removal and destructive revalidation. All cases
run through both local and SSH CLIs. The scanner unit regression additionally
counts hashes to establish that archived immutable contents are not read.
Destructive cases include changed permissions and selected timestamps;
unsynchronized timestamp changes remain deletable when content is unchanged.

`TestLiveXattrs` exercises local/SSH attribute creation, binary/empty/large
values, metadata-only updates, removals, conflicts and direction overrides,
directory subtrees, read-only staging, explicit POSIX ACL attributes, followed
targets, merge preservation, disabled sync, ignore/override rules, native
profile defaults and archive reloads. `rmxattr` removes attributes through the
real filesystem. Read-only fixture directories are unlocked only after all
assertions, before disposable-replica cleanup. Unit regressions cover raw name
bytes, schema-1 migration and concurrent source/destination attribute changes.

`TestUnsafeFastcheck` adds 18 local/SSH checks for the explicit unsafe option:
disabled behavior, unchanged pseudo-versions after disabling it,
conservative updates after touches, copied subtree history, real rehashes of
archived files, differing sizes and physical spellings, type changes, native
profile precedence and synchronized metadata comparisons. Unit regressions
count actual hashes, retain schema-2 xattrs during schema-3 upgrades, preserve
pseudo markers through metadata updates, reject destination type changes and
reject transferred bytes that differ from the current source.

`TestPermanentIgnoreCommands` exercises `I`/`N`/`E`, literal metacharacters,
invalid filename bytes, dotfile/extension rules, reviewed rows, selectors,
`ignorenot`, save failures/EOF, permissions, links, named profiles and
`addprefsto` locally and over SSH. Forced retries and unignore runs check
both persistence and retained archive versions. `TestPermanentIgnoreFileRoot`
checks empty-path behavior; `TestIgnoredEmptyRootScope` checks ancestor pruning
and root/child exceptions. Real PTYs cover both terminal input modes, failure
acknowledgement and already-planned directory copies. Native Pkl unit tests
preserve program source and links, skip marker examples inside literals,
round-trip byte/control-character rules and serialize concurrent saves.

`TestRepeatParity` verifies a second sync in a running process.
`TestPortDaemonConfig` exercises the executable with the port's `daemon`,
`watchBackend`, and `watchScanInterval` settings. These extensions have no upstream
equivalents and are reported separately from differential parity.
The safety-rescan case changes a file through a shared memory mapping while
keeping its file descriptor open. Linux inotify does not report mmap writes,
so the test requires both copied content and an explicit periodic-rescan audit
event. This limitation is documented in [inotify(7)](https://man7.org/linux/man-pages/man7/inotify.7.html#NOTES).

The reference-health selftest also sets an unwanted backup environment value
and checks that its sentinel survives, protecting the harness's temporary-directory
boundary against upstream's environment-over-preference precedence.

`TestTerminalColors`, `TestTerminalDiff`, `TestTerminalProfileChooser` and
`TestTerminalMergeConfirmation` drive real PTYs with pinned tui-test 0.1.0.
They assert rendered colors, default color suppression in dumb-TTY mode,
single-key versus line input, custom diff invocation and file arguments,
profile labels and numeric shortcuts, and accepting or rejecting merged output.
The `height` preference has no consumer in upstream's text UI; its CLI probe
checks acceptance rather than inventing a terminal-layout effect.

An inventory entry is a lifecycle probe, supplemented by the context-specific
checks above. It does not establish every combination or possible effect of a
preference. A passing reference-only check is not evidence of port parity.

## Scope and platform differences

`TestPreferenceDocumentationCommands` compares early command precedence,
presence/false behavior, output streams, format selection and absence of
profile/state side effects. Native TeX/mdoc content describes Pkl/Go preferences.
`TestLastUIOptionWins` checks ordinary propagation after an earlier graphic UI
option is overridden by text; it does not qualify graphical UI support.

`TestConnectionOnlyMode`, `TestConnectionOnlyValidation` and
`TestConnectionOnlyFailedServer` verify connection-only exit boundaries,
configuration/transport failures, quiet status, unchanged files/history and
ordinary restart through local/SSH CLIs. `TestListenWithoutSocket` checks the
listener preference is inactive in ordinary synchronization, matching Source;
it does not establish socket transport support.

`TestHelpCommandOrdering` checks special help parsing, literal values, rejected
prefixes, diagnostics/usage streams and absence of state creation through both
executables. `TestDocumentationTopics` covers all eleven upstream section names
and unknown topics. Native manual content describes Pkl, SQLite and Go peers;
its embedded schema/options are asserted separately from Source topic recognition.

The legacy relocation variants of `TestArchiveIdentityPreferences` retain
upstream's own archives while restoring the port's pre-upgrade hashed filename
and raw-root metadata. Moving one/both roots, reversal, deletion propagation,
database inode and restart are checked through local/SSH CLIs. Native unit
tests separately retain an open WAL observer and reject ambiguous histories.
They do not qualify old SSH connection-address changes or OCaml archive reuse.

`TestEmptyUnisonEnvironment`, `TestEmptyBackupEnvironment` and
`TestMissingHomeEnvironment` separately launch both executables. They check
empty state paths before local/SSH synchronization or server startup, empty
backup override precedence versus unset values, and missing HOME before
version/help/argument parsing. Exit codes, surviving files, absent profile
creation and exact retained backup contents are asserted. These cases do not
establish Windows home-directory rules.

`TestFractionalTimes` and `TestSSHFractionalTimes` exercise C-META-2 through
both executables: truncated-second tolerance, negative values, unchanged
archive refreshes, float-rounded direction ties, epoch zero and microsecond
write precision. The negative fractional write failure checks exit 2, the
surviving source, absent destination, retry and recovery. Its private staging
artifacts are independently asserted before user-file tree comparison:
reference mode 0600, port remote mode 0644, exact payload and naming shape.
The local port removes its failed temp; remote staging remains resumable
under C-XFER-1.2. These explicit differences are not generalized tree filters.

The translated suite follows upstream's fixture/sync/assert method and regression
groups through executable interfaces. It uses native logs and audit records in
place of OCaml transport callbacks, and SSH in place of the upstream socket RPC.
It does not claim exhaustive operation sequences, every possible filesystem
failure, or equivalence of implementation internals.
The Watchman backend has its own optional integration tests under `internal/`.

The port supports SSH with a different wire protocol and SQLite archives.
Upstream's socket transport and cross-version wire/archive compatibility tests
cannot run against it directly. Windows parity and platform-specific resource
fork behavior also remain unverified. The workflow does not claim those checks.
