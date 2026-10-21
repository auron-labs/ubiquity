# Review fixes and regression evidence

The review of `ffbf7d978dbfeb084be84bc09db8e9137bcbb8ea` produced 28 findings. R01–R28 each fix one finding. R29–R31 fix three related issues confirmed while validating the stack. Every slice has its own commit, regression tests and pull request.

The individual PRs are stacked: R01 targets `main`, and each later PR targets the preceding branch. For separate merges, merge in order and retarget the next PR to `main`. The integration PR from `fix/review-complete-stack` targets `main` and contains the entire tested stack plus this index.

| Issue | Fix / pull request | Regression coverage |
|---|---|---|
| R01 | [Preserve descendant conflicts and atomic directory boundaries](https://github.com/aaronflorey/unison-rs/pull/1) | TestDirectoryDeletionConflictsWithDescendantChanges (both directions, edits and creations), TestAtomicDirectoryConflictsOnIndependentChildEdits, TestSubtreeConflicts (three live reference scenarios) |
| R02 | [Preserve root scan failures instead of propagating deletions](https://github.com/aaronflorey/unison-rs/pull/2) | TestUnreadableRootPreservesReplicaAndArchive with confirmbigdel both enabled and disabled, plus recovery after permissions return |
| R03 | [Verify copied bytes against the detected source fingerprint](https://github.com/aaronflorey/unison-rs/pull/3) | TestTransferRejectsSourceChangedDuringRead verifies rejection, destination preservation and recovery; complete local/session/parity suite covers rsync and subtree copying |
| R04 | [Revalidate destination contents and descendants before replacement](https://github.com/aaronflorey/unison-rs/pull/4) | TestDestinationChangesAfterScanArePreserved covers same-length/restored-mtime file edits and edits inside a recursively deleted directory |
| R05 | [Guard metadata-only synchronization against concurrent content edits](https://github.com/aaronflorey/unison-rs/pull/5) | TestMetadataPropagationPreservesConcurrentContent injects edits before and during SetProps and checks content survival plus conflict detection on the next run |
| R06 | [Create unpredictable exclusive transfer temporary files](https://github.com/aaronflorey/unison-rs/pull/6) | TestWriteTempRejectsPredictableSymlinkAndKeepsConcurrentCopies and TestServerWriteTempsAreExclusive verify outside-file preservation and independent in-flight transfers |
| R07 | [Delete archive subtrees using literal case-sensitive prefixes](https://github.com/aaronflorey/unison-rs/pull/7) | TestDeleteUnderUsesLiteralCaseSensitivePaths and TestDeletingWildcardDirectoryPreservesSiblingHistory cover literal prefixes and a deletion/resurrection sequence |
| R08 | [Reject synchronization subpaths that escape their roots](https://github.com/aaronflorey/unison-rs/pull/8) | TestLoadRejectsPathsOutsideRoots and TestTreeRejectsEscapingSubpaths cover parent components, absolute paths, NUL bytes and absence of archive side effects |
| R09 | [Validate direction and cancellation root preferences eagerly](https://github.com/aaronflorey/unison-rs/pull/9) | TestInvalidRootPreferencesFailBeforeSynchronization exercises unmatched and ambiguous values for ten preferences and valid force/prefer roots |
| R10 | [Release the SSH connection mutex after aborting a read stream](https://github.com/aaronflorey/unison-rs/pull/10) | TestEarlyStreamCloseReleasesConnection exercises unread buffered data, a subsequent request and idempotent connection Close without requiring an SSH service |
| R11 | [Reuse synchronization history when the root order changes](https://github.com/aaronflorey/unison-rs/pull/11) | TestReversedRootsPreserveDeletionHistory covers reversed runs and reuse of a legacy reverse-order archive, with subsequent repeat runs |
| R12 | [Use actual unchanged source state for forced synchronization](https://github.com/aaronflorey/unison-rs/pull/12) | TestForcedUnchangedSourceUsesActualSnapshot covers forced creation removal, restoration after modification/deletion/chmod, and a subsequent fastcheck=false content edit |
| R13 | [Preserve synchronization history below ignored directories](https://github.com/aaronflorey/unison-rs/pull/13) | TestIgnoredParentPreservesDescendantHistory verifies ignore, one-sided edit and unignore without a false conflict |
| R14 | [Stage and safely commit file, directory and symlink replacements](https://github.com/aaronflorey/unison-rs/pull/14) | TestTypeReplacementsPropagateAndRemainStable covers six type transitions and full-scan repeats; TestFailedDirectoryReplacementPreservesOldDestination injects a failed child transfer |
| R15 | [Treat missing requested subpaths as absence during scanning](https://github.com/aaronflorey/unison-rs/pull/15) | TestAbsentRequestedPathsCanBeCreatedAndDeleted covers files/directories and out-of-scope preservation; TestMissingRootStillFails preserves the root-loss guard |
| R16 | [Match case-insensitive paths while preserving replica filenames](https://github.com/aaronflorey/unison-rs/pull/16) | TestCaseInsensitiveReplicaNames, conflict/collision/subtree/scoped-path regressions and TestCaseInsensitivePaths live reference scenarios cover edits, deletion, case-only rename and filename preservation |
| R17 | [Preserve destination permission bits outside the sync mask](https://github.com/aaronflorey/unison-rs/pull/17) | TestContentReplacementPreservesUnsyncedPermissionBits covers perms=0 and execute-only masks during content replacement |
| R18 | [Translate Unix special permission bits and apply them after chown](https://github.com/aaronflorey/unison-rs/pull/18) | TestSetPropsPreservesUnixSpecialBitsAfterOwnership checks sticky directories, setuid files and setgid files with owner/group synchronization enabled |
| R19 | [Finalize directory properties after staging their children](https://github.com/aaronflorey/unison-rs/pull/19) | TestReadonlyDirectoriesFinalizeAfterChildren covers nested 0555 directories with times=true, stable repeat synchronization and subsequent deletion |
| R20 | [Update followed symlink targets while preserving the links](https://github.com/aaronflorey/unison-rs/pull/20) | TestFollowedDestinationUpdatesTargetAndPreservesLink, TestFollowedExternalDirectoryCanBeCopied, wire target round-trip, and TestFollowedDestination live reference parity |
| R21 | [Synchronize regular-file roots instead of dropping their updates](https://github.com/aaronflorey/unison-rs/pull/21) | TestRegularFileRootsConflict and TestRegularFileRootsSynchronizeAndTrackDeletion cover conflicts, initial missing destination, no-op repeat, reverse edit and deletion; missing directory-root regression still passes |
| R22 | [Exclude interrupted transfer files and staged directories from scanning](https://github.com/aaronflorey/unison-rs/pull/22) | TestInterruptedTransferTempsNeverSynchronize covers incomplete file and directory transfers while confirming ordinary data still propagates |
| R23 | [Register fresh fsnotify watches after directory recreation](https://github.com/aaronflorey/unison-rs/pull/23) | TestFSNotifyRecreatedDirectoryRetainsCoverage waits for re-registration and verifies a new child event after remove/recreate |
| R24 | [Require successful Watchman initialization and subscription at startup](https://github.com/aaronflorey/unison-rs/pull/24) | TestWatchmanStartupReportsWatchProjectFailure, TestWatchmanStartupReportsSubscriptionFailure and TestWatchmanStartupPreservesBufferedEvents run a deterministic fake CLI through real subprocess pipes |
| R25 | [Rescan and reconnect after Watchman recrawls and stream failures](https://github.com/aaronflorey/unison-rs/pull/25) | TestWatchmanFreshInstanceAndWarningsRequireRescan and TestWatchmanProtocolErrorReconnects cover empty recrawls and errors on a live stream; real Watchman 4.9.0 watcher and daemon integration also executed |
| R26 | [Subscribe to Watchman directory and symlink changes](https://github.com/aaronflorey/unison-rs/pull/26) | TestWatchmanSubscriptionIncludesDirectoriesAndLinks checks actual outbound query semantics and relative roots; TestWatchmanDirectoryAndLinkEvents executes real Watchman creation/deletion notifications for empty directories and dangling links |
| R27 | [Synchronize SSH stderr writes and diagnostic snapshots](https://github.com/aaronflorey/unison-rs/pull/27) | TestConcurrentSSHStderrDiagnostics runs simultaneous writes/reads under the race detector and checks the bounded trailing-data contract |
| R28 | [Parse Unison-compatible integer preference literals consistently](https://github.com/aaronflorey/unison-rs/pull/28) | TestIntegerLiteralsReachProfileUnchanged and TestIntegerPreferenceLiterals validate accepted/rejected forms and five live reference permission-mask scenarios |
| R29 | [Preserve filesystem error classification across the remote protocol](https://github.com/aaronflorey/unison-rs/pull/29) | TestWireErrorsSupportFilesystemPredicates and TestStdioRemoteProtocol run the actual client/server through process pipes, covering chunked transfers, staged directory creation, remote followed targets and ENOENT |
| R30 | [Preserve raw root selectors when canonicalizing endpoint paths](https://github.com/aaronflorey/unison-rs/pull/30) | TestRawSymlinkRootSelectorsRemainEffective covers force plus global/partial noupdate through aliased root arguments |
| R31 | [Refuse ambiguous duplicate legacy synchronization archives](https://github.com/aaronflorey/unison-rs/pull/31) | TestDuplicateOrderedArchivesFailBeforeChangingFiles verifies fatal detection, unchanged destination and preservation of both databases; single-archive reuse remains covered by R11 |

## Executed validation

- `go test -count=1 -race -json ./...`: passed on each of the 31 slice commits. The final source commit is `5f82220be4b8dbf83cfb7bb805b5539e09ae3dd8`; its log records 207 passing test events (including parent tests), four skipped OpenSSH service tests, and no failures. Ten packages passed; six packages contain no tests.
- `go vet ./...` and `git diff --check`: passed on every slice.
- 41 local scenarios reran the actual reference Unison 2.53.8 alongside the Go binary. The shared harness compared exit codes, normalized decisions and final trees, including selected deterministic mtimes.
- All 31 additional review scenarios were replayed against the final Go build and the reference. Their exit-code sequences and final destination trees matched. These extra replay comparisons do not claim complete output equivalence.
- Both fsnotify integration and real Watchman 4.9.0 watcher/daemon integration executed and passed. Watchman protocol tests separately covered startup failures, buffered events, empty recrawls, reconnection and all relevant file types.
- The actual client and server ran over subprocess pipes in `TestStdioRemoteProtocol`: chunked push/pull, directory staging, followed target updates and remote missing-file classification passed.

## Evidence files

- [Machine-readable summary](evidence/review-summary.json) records the tested commit, commands, skips and per-fix commit/PR mapping.
- [Final unmodified Go JSON log](evidence/review-tests.jsonl.gz) is gzip-compressed; its uncompressed SHA-256 is `2704f1b35d196b076217ccad3a176d57dfa88f92dd5055b82f9164b7589a582d`.
- [Before-fix test output](evidence/review-before.log.gz) preserves the failing regression runs used during implementation.
- [Extra replay comparisons](evidence/review-replays.json) and [raw replay output](evidence/review-replays.log.gz) preserve the 31 additional scenario results.

## Scope and remaining gaps

The fixes are **proven for their tested scope**. The complete port remains **partly proven** against `plan.md`: a green implemented suite does not prove every inventoried preference or every platform.

This validation used Linux, Go 1.26.0, rsync 3.2.7 and the official static Unison 2.53.8 release executable (OCaml 4.14.2). The pinned reference source checkout was unchanged. All filesystem and archive fixtures were isolated.

The environment has no working localhost OpenSSH service. `TestSSHSync` and the three `TestSSHCorpus` service scenarios skipped; the subprocess protocol test does not establish OpenSSH authentication or transport parity. Earlier recorded SSH results in PARITY.md are historical, not evidence from this run.

These PRs do not implement every previously deferred preference family, including general backups/retention, immutable behavior, numeric-ID semantics and logging/output compatibility. Existing documented protocol/configuration differences remain subject to the project's scope decisions. If both old ordered archive databases exist, synchronization now stops and preserves both for explicit recovery; it cannot infer which history is authoritative.
