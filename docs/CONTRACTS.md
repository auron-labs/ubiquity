# Contracts

Behavioral contract for the Go port of Unison. Each rule has a stable ID
(`C-*`), Given→When→Then form, reference implementation citation
(`.ref/unison-src/src/`, v2.53.8 = `36bdb88f`), priority, and test links.
Execution scope per docs/TODO.md: CLI, daemon, local sync, SSH sync,
external merge commands and Linux metadata preferences. GUI, socket server,
plugin system, legacy archive/wire compatibility and macOS resource forks
remain excluded. Linux xattr synchronization and explicit POSIX ACL xattrs
are exercised through local and SSH workflows; other platforms' native ACL
implementations are not established by the Linux lane.

## 1. Invocation & CLI

**C-CLI-1** (P1) Positional args are `[profile]` | `[root1 root2]` |
`[profile root1 root2]`. Two explicit roots select the "default" profile.
With no positional args, use the default profile; `-i` opens profile
selection in this case. Explicit roots/profile bypass the chooser.
Positional, profile and `-root` values accumulate; require exactly two
roots rather than silently choosing a pair from a larger list.
(uicommon.ml:1170-1211)

**C-CLI-2** (P1) Every non-CLI-only preference is also a flag `-name`.
Bools take no arg (`-auto`) or an attached value (`-auto=false`); a
separate arg is NOT consumed (`uarg.ml:100-104`). Non-bools take
`-name v` or `-name=v`. List prefs repeat and accumulate into the
profile's list; scalars override.
Boolean CLI values are exactly `true` or `false`; `dumbtty` is a boolean,
so `-dumbtty=default` is a usage error. Tri-state options accept any value
and resolve it as Source does: `yes`/`true` are true, `default`/`auto` are
default, and anything else is false (`prefs.ml:337-343`). The Pkl `dumbtty` sentinel `"default"` selects its automatic
environment default; it does not add a CLI boolean literal.
Options use one leading dash. GNU double-dash spellings, a bare `--` and a
bare `-` are unknown options, rather than aliases or an end-of-options marker.
Such strings remain literal when consumed as a preference's required value.

**C-CLI-3** (P1) Unknown option, missing argument, or wrong argument type
→ usage message + `exit 2` (`uarg.ml:57-72`, `prefs.ml:607-613`). The
diagnostic is prefixed with the invoked program name (`argv[0]`) and ends
with a period.

**C-CLI-4** (P1) `-version` prints version, exit 0. `-doc <topic>` prints
docs, exit 0. An unknown topic prints
`Documentation topic T not recognized:` and `Type "unison -doc topics" for a list`
on stdout. `-ui text` selects the text UI; `-ui graphic` prints
`This Unison binary only provides the text GUI...` and the short usage on
stderr, and any other value prints the option listing on stdout; both exit 1.
A missing profile, no roots and too many roots print the short usage
(`Usage: unison [options]` ...) on stderr before their message (`Profile 'P'
does not exist (looking for file F)`, none, `unison was invoked incorrectly
(too many roots)`) and exit 1.
`-server` starts the remote server on stdio; `-socket` is rejected (out
of scope). (`main.ml:180-300`)
`-help` is special during argument parsing: print the public options on
stdout and exit 2 immediately, ignoring any attached value and later arguments.
An earlier argument error still wins; a required value named `-help` is data.
Argument diagnostics go to stderr and their usage/options listing to stdout
(`ubase/uarg.ml:54-104`). `-usage` is not a registered Source option.
The native built-in manual recognizes all eleven upstream topic names plus
`topics` and `all`; `preferences` additionally prints the embedded annotated
Pkl schema. Its text describes native profiles, archives and transport instead
of reproducing OCaml-specific instructions. Documentation, version and help
do not create state or require Pkl evaluation (subject to the Unix HOME startup
rule in C-CLI-6).

**C-CLI-5** (P1) Exit codes: 0 ok, 1 some items skipped (incl.
unresolved conflicts), 2 non-fatal failure, 3 fatal. Combined via
`exitCode (anySkipped, anyFailure)` (`uicommon.ml:1213-1222`).
Progress lines go to stderr unless `terse` or `silent`: `<version>: Contacting
server...` (also hidden by `contactquietly`), `Looking for changes`, `Reconciling
changes`, `Propagating updates` and `Saving synchronizer state`. The planned
transfer summary (`N items will be synced, M skipped` with the bytes each way)
and the synchronization summary follow the action log's console rules; a run with
nothing to propagate reports `Nothing to do: ...` (no items) or `No updates to
propagate` (only skipped items) instead of the last two progress lines. During
propagation a transient `NN%  done/total  (bytes of bytes)  ETA` meter is drawn
on stdout and erased around each action-log line.
Silent mode suppresses normal progress and successful decision rows, while
unresolved conflicts and path errors remain visible (`uitext.ml:418-425,
568-581`).

**C-CLI-6** (P2) Profiles live in the state dir (`$UNISON` or
`~/.unison`). Both engines try the exact filename first, including
extensionless files. The reference then tries `<name>.prf`. The Go entry
point tries `<name>.pkl` followed by `<name>.prf` (see D-1). Missing named
profiles exit 1 (`prefs.ml:29-32`, `uicommon.ml:1205-1210`).
Fallback invocation creates the default native profile before root validation;
explicitly naming a missing `default` profile still exits 1. See D-1 for the
native file's persistence and failure behavior.
Presence matters: an empty `UNISON` is an empty state path, not a request to
fall back to `~/.unison`. Directory creation then fails with exit 3 during
normal startup or exit 1 in `-server` mode. On Unix, if both `UNISON` and
`HOME` are absent, initialization fails with exit 2 before argument parsing,
including help/version requests. Empty values remain present
(`ubase/util.ml:264-274,522-564`, `main.ml:252-263`).

**C-CLI-7** (P2) Root syntax: `path`, `file://path`, `ssh://[user@]host[:port]/path`.
`socket://` rejected (out of scope). (`clroot.ml:239-272`)

**C-CLI-8** (P2) Removed prefs (`rshcmd`, `rshargs`, `copyquoterem`,
`sshversion`) error out, not silently ignored (`prefs.ml:352`).
Source-private negotiated preferences (`links-aux`, `rsrc-aux`, internal
Unicode/host flags) are unknown public CLI options, including their original
mixed-case spellings. `rootsname`, `numericids2`, `watchinterval`, `retrydelay`
and `maxdelay` are likewise unknown, not configurable retry controls. Refuse
with exit 2 before version output. `TestRejectPrivateOptions` compares all 17
spellings through both executables.

**C-CLI-9** (P2) Aliases: `pretendwin`→`ignoreinodenumbers`,
`numericIds`→`numericids`, `confirmbigdeletes`→`confirmbigdel`,
`mirror`→`backup`, `mirrornot`→`backupnot`, `backupcurrent`→`backupcurr`,
`backupcurrentnot`→`backupcurrnot`, `backuplocation`→`backuploc`,
`mirrorversions`/`backupversions`→`maxbackups`, `killServer`→`killserver`,
`showArchiveName`→`showarchive`, `host`→`listen`, `testServer`→`testserver`,
`moves-experimental`→`movesexperimental`, `watchBackend`→`watchbackend`,
`watchScanInterval`→`watchscaninterval`, `clientHostName`→`clienthostname`.
The lowercase `-clienthostname` and `-movesexperimental` and the camelCase
`-movesExperimental` are unknown options, as upstream spells them only
`clientHostName` and `moves-experimental`.

**C-CLI-10** (P1) `fat=true` changes defaults to `perms=0`,
`dontchmod=true`, `ignorecase=true`, `links=false`, and
`ignoreinodenumbers=true`. Explicit profile and CLI values for those
preferences, including `false` or `default`, override the FAT defaults.
CLI `fat` overrides must take effect before derived profile defaults are
evaluated. (uicommon.ml:852–859)

Target: derived defaults in `pkl/Unison.pkl`, CLI FAT evaluation in
`internal/prefs/load.go`, then normal settings resolution in `session.Load`.
`TestFATProfileDefaults` exercises native profiles, CLI enable/disable and
explicit default-valued overrides locally and over SSH.

**C-CLI-11** (P1) Invalid `repeat` specifications fail initialization with
exit 3. This differs from recoverable propagation failures (exit 2).
The real CLI `repeat/no-such-interval` checks establish this behavior.

**C-CLI-12** (P1) When no archive exists, display the first-sync warning
even in silent mode. Interactive runs must acknowledge it before scanning;
EOF or an explicit refusal at that warning exits 3 without establishing
history. After reconciliation, checkpoint first-sync history and matching
entries before any item or dangerous-deletion prompt, even when all items
are conflicts. EOF at an item prompt must not erase that checkpoint
(`uitext.ml:1317-1333`). Empty roots establish history too.
`ignorearchives` suppresses the warning.
Read prompt commands from one shared input stream; dumb-TTY input lines
provide individual command characters, including buffered responses for
later prompts. EOF is fatal rather than an implicit negative answer
(`uitext.ml:216-291,1014-1035`, `update.ml:1373-1405`).

**C-CLI-13** (P1) The text UI accepts per-item directions, skipping,
navigation/reversion, diff and proceed/review/quit commands. With `dumbtty`
disabled, a terminal accepts keys without a newline and restores its original
settings on exit; preserve terminal signals and allow blocked input to be
canceled. Non-terminal input falls back to line commands.

Reconciliation rows show replica 1's status to the left of the direction
arrow and replica 2's to the right, followed by the path. An unchanged side
is blank. A new file is labeled `new file` on the side where it was created,
but only `file`, `link` or `dir` when no archive existed. Each status is padded
to eight columns and the row ends with two spaces. Rows for path errors show
`error` in place of the arrow. Batch runs follow each row with the per-replica
details (root label, state, modification time, size, permissions) unless `terse`
or `silent`; a path error is followed by its message. Interactive listings begin
with a header naming the two roots.
Echo each key typed at a prompt, since a terminal in key mode does not.
A key no command accepts reports `Unrecognized command 'K': try again  [type '?' or F1 for help]`;
Enter with no default reports `No default command [type '?' or F1 for help]`.
`?` lists the commands of the reconciliation, proceed, first-sync, merge and
dangerous-deletion prompts. EOF reports
`Error: Failure reading from the standard input (End of file)` and exits 3.

Explicit `color=true` enables ANSI colors even with `NO_COLOR`, `TERM=dumb`,
non-terminal output or dumb-TTY input. Automatic color requires both output
streams to be terminals, `NO_COLOR` to be absent, `TERM` other than `dumb`,
and dumb-TTY to be disabled. Direction, conflict, merge, partial-error and
error colors follow `uitext.ml:101-155`.

The diff command receives shell-quoted `CURRENT1`/`CURRENT2`, or
`OLDER`/`NEWER` according to scanned modification times. If `CURRENT1` and
`NEWER` are absent, append both current paths. Local paths refer to the files
as they exist when diff is requested, including edits made during review.
Remote inputs use verified local staging files, removed after display.
Display stdout, separate stderr and nonzero process-status diagnostics;
continue interaction after a nonzero diff exit. Honor `PAGER` when present,
temporarily restoring terminal settings for it. Diff does not weaken
propagation's concurrent-change checks (`files.ml:956-1039`,
`external.ml:127-150`, `uitext.ml:435-449`).

Target: `internal/session/{textui,diff}.go`, `internal/terminal`. Core direction/proceed
commands, colors, diff and terminal restoration have executable checks.
`TestDecisionLineReplicaColumns` checks the row layout; `TestNewFileDisplay`
compares creation on either side locally and over SSH.
Matching commands are specified in C-CLI-16 and suspend/resume in C-CLI-17.
Permanent ignore commands are specified in C-CLI-19.

**C-CLI-14** (P1) With no positional profile/roots, `-i` lists valid named
profiles and their roots, labels and shortcut keys. Read `.pkl` and `.prf` metadata
using the normal profile loader. Warn and skip malformed profiles; ignore
lock/transfer temporary names and nameless files. Reject duplicate explicit
numeric keys or keys outside 0–9. Default-profile automatic key is `d`;
other automatic keys and menu ordering follow `uitext.ml:1526-1550`,
including its initial-zero collision behavior.

No profiles or more than ten profiles falls back to the default profile;
the latter also lists available names. Enter, `n` or `/` selects no profile
and exits 0; `q` or EOF exits 3. Batch/silent synchronization preferences do
not suppress the selector. Restore terminal settings after selection and
preserve buffered commands for the subsequent synchronization prompts
(`uitext.ml:1560-1674`, `uicommon.ml:873-938`).

Target: `internal/session/profiles.go` and `cmd/unison/main.go`.
Fallback invocation creates a default native profile as described in C-CLI-6;
the Pkl storage format remains the D-1 difference.

**C-CLI-15** (P1) Stable reconciliation ordering compares, in order:
conflicts/problems first; partial errors first; `sortfirst` matches first;
`sortlast` matches last; created items first when `sortnewfirst` is enabled;
ascending selected-action byte count when `sortbysize` is enabled; and raw
replica-1 path bytes. Pattern matching uses the normal case/Unicode policy.
Validate sorting patterns before synchronization (`pred.ml:101-109`).

Selected-action size is zero for conflicts, merges, links, deletions and
property-only updates; file copies use the source side's size. Directory
estimates merge updated children with retained archive children, excluding
deleted, replaced and unreadable subtrees (`common.ml:370-407`,
`update.ml:3240-3312`). Startup ordering uses recommendations before
force/prefer/constraint overrides (`recon.ml:834-835`).

Proceed-menu `N` sorts by name and clears pattern/new-first preferences;
`S` likewise resets preferences then sorts by size; `W` toggles new-first
without clearing other preferences; `D` restores configured defaults; `R`
reverses the current list. These sorts use current choices, including manual
directions (`sortri.ml:62-152`, `uitext.ml:1210-1232`). Changes are temporary
to the synchronization session. Target: `internal/session/sort.go`, shared
by initial reporting/propagation order and the interactive proceed menu.

**C-CLI-16** (P1) Text-UI selectors push dynamic predicates: `A`/`*`
matches everything; `1`, `2`, `C`, `M` match current directions; `P`/`=`
matches property-only differences. `X`/`!` inverts the top predicate,
`&`/`|` combines the top two, `D`/`_` pops, and `U`/`$` clears the stack.
Missing operands report an error without changing the stack. Active bulk
actions affect matching rows after the current item and keep the current
position; predicates observe directions changed by earlier actions.
Direction actions, skip, revert, invert, newer/older, changed-content,
details and diff support matching. Failed bulk direction actions do not
print the single-item failure callback. `-` discards matching following
items without advancing their archives. `l`/`L` filters the remaining
listing including the current row; `%` and `+` operate on all following
items regardless of matching. Proceed-menu review starts with an empty
stack (`uitext.ml:527-565, 667-735`). Target: `internal/session/matching.go`
and `textui.go`.

**C-CLI-17** (P1) Immediate terminal input retains job-control signals.
On `SIGTSTP`, restore the saved terminal settings and stop with the default
`SIGTSTP` action. On `SIGCONT`, rearm suspension handling and restore
immediate input if the UI owns the terminal. A pager retains its normal
canonical/echo settings on continue; immediate input resumes when paging
finishes. Repeated stops and the transition from profile selection to
synchronization preserve this behavior (`uitext.ml:56-91, 435-449`).
Line-input mode leaves normal terminal job control in place. Target:
`internal/terminal/input.go`. Linux uses the kernel signal action while
stopping because Go's installed `SIGTSTP` handler ignores it after
`signal.Reset`; restore the Go handler before accepting the next suspension.

**C-CLI-18** (P1) Archive identities use `//host/absolute-path`. The
client host defaults to `UNISONLOCALHOSTNAME` (including an empty value),
otherwise `gethostname()`. `clientHostName` overrides only local roots;
an explicit empty value is an override. SSH uses the server's own hostname
and symlink-resolved root, independently of the connection hostname/user/port
(`os.ml:24-41`). Pkl receives the computed default as an evaluator property;
profile and CLI values still override it.

Every `rootalias` rule must contain exactly one literal ` -> ` separator.
Trim each side, compare the complete canonical name, and apply one replacement
without chaining. The last CLI/profile entry wins for duplicate left sides.
The resulting names identify the archive pair and stable replica orientation.
`showarchive` (alias `showArchiveName`) prints each root's name, the sorted
comma-separated pair and pinned upstream format 23, with their MD5 diagnostic
hash (`update.ml:159-244`). SQLite filenames remain the D-2 format below.

Legacy Go archives without host identities adopt the first successful run's
canonical identities. Retain their database/WAL paths and create a canonical
filename symlink to the existing file; SQLite resolves it to the same WAL.
Bind upgraded names transactionally without changing replica orientation.
When roots were relocated before their first upgrade, derive legacy root-path
candidates from canonical identities after aliasing. Retain the current SSH
connection address when reconstructing an old remote URI. Validate stored
root metadata before adopting a candidate; explicit old paths take precedence
when crossed aliases determine replica orientation. Moving either or both
roots, reversing order, restarting and preserving an open WAL observer are
qualified. Old SSH usernames/connection hostnames/ports cannot be inferred
from host/path archive aliases; changing those before upgrade, or arbitrary
aliases that do not encode the old paths, remains unqualified. This is native
Go migration, not OCaml archive interchange.
Reject distinct matching histories and dangling/corrupt selected archives
before propagation. Targets: `session/archive_identity.go`, `state/archive.go`,
replica/server handshake. Protocol 0.4.0 introduced canonical server identity;
current protocol 0.15.0 also requires matching Source pattern semantics, structured
cross-device rename errors, per-directory entry flags, boot IDs and flushes.
Older peers fail negotiation; peers before 0.14.0 speak JSON and fail on the first frame, with the remote diagnostics in the error.

**C-CLI-19** (P1) Text-UI `I`, `N`, `E` add literal path, basename and
extension ignore rules for the current row, independently of matching
selectors. Quote glob metacharacters and the map separator. An extension
rule is `Name {,.}*{suffix}`; with no dot, use the complete basename.
Remove matching rows from both reviewed and remaining items. Apply the
new rules to later scans, while retaining the original scope of already
planned directory transfers and their verification snapshots
(`uitext.ml:511-524, 781-794`, `uicommon.ml:459-516`).

Preserve source edge behavior: an `ignorenot` exception or a dotfile whose
entire name is its extension can leave the current row unignored. It then
also occurs in the reviewed list and shares subsequent direction changes;
a duplicate transfer can finish partially with exit 2. `I` can ignore the
empty file-root path; `N`/`E` on that root fail with exit 3 without changing
the files. Pending ignored updates do not advance archive versions; the
earlier equal-version checkpoint still follows C-CLI-12.

Update the active matcher before saving. `addprefsto` chooses the destination
profile; otherwise save to the selected profile. Profile names, including
leading-slash spellings, are resolved beneath the state directory using the
existing-name/suffix rule. A save failure warns and requires Enter; EOF there
is fatal. The ignore remains active in the current process even if saving
fails (`ubase/prefs.ml:758-793`). Reused settings share explicit interactive
state while their configuration remains unchanged.

Append each new rule as an `ignore =` assignment in a PRF profile. In Pkl
profiles, preserve arbitrary `ignore` expressions and append rules to
the managed `interactiveIgnore` listing. Recognize its module-level markers,
excluding examples inside literals or other comments; preserve source outside
it, permissions and
symlink/hardlink identity. Validate native Pkl before writing and serialize
concurrent saves. New destination profiles amend a content-addressed embedded
schema stored beside them. Encode invalid filename bytes and control characters
losslessly in the generated listing; decode before pattern compilation.
Targets: `session/ignore.go`, `prefs/ignore.go`, `prefs/pkl_block.go`.

**C-CLI-20** (P1) The action log defaults to enabled at `unison.log` beneath
the state directory. Resolve relative `logfile` paths there; accept absolute
paths directly. Append, create new files with mode 0600, preserve existing
permissions, and do not create missing logfile parent directories. Open errors
are fatal before synchronization; write errors are ignored. Console action
messages remain independent of `log`; `silent` suppresses console output while
retaining file logging, unless debugging is requested (C-CLI-21)
(`ubase/trace.ml:110-205`).

After profile evaluation, log a startup header and the raw root strings,
including on empty or unchanged runs. Do not invent a synchronization summary
for a run without transfers or skips. Log propagation start/finish, operation
begin/end, failures, synchronization summaries and skipped paths. Use canonical
local paths and the remote server's canonical hostname/path in actions; do not
apply archive aliases. Merge commands/results include their exit status.
Color summaries strip ANSI formatting before reaching the file
(`uicommon.ml:1072-1096`, `transport.ml:88-111,278-403`,
`uitext.ml:1045-1180`, `files.ml:1247-1253`).

Keep the file descriptor across repeat-mode runs. SIGUSR1 closes it and the
next message reopens the configured name. Preserve upstream's raw-versus-resolved
filename comparison: relative names reopen for every message, while unchanged
absolute names retain their descriptor until SIGUSR1. The port identifies its
own runtime/version in headers; concurrent action-message ordering is not
required to match upstream scheduling. Targets: `trace/log.go`,
`session/actionlog.go`, `session/session.go`, `session/merge.go`.

**C-CLI-21** (P2) Debug module names are case-sensitive. An empty list disables
diagnostics; an unknown name enables no named producer. `module+` enables
both that verbose module and its base. `all` enables names not ending in `+`;
`all+` and `verbose` enable every producer. Any nonempty list enables generic
messages and echoes logging-only messages, including startup roots, even with
`log=false`, `terse` or `silent` (`ubase/trace.ml:31-100,165-186,269-279`).

The port reports real `update` scans/detected changes, verbose `update+`
metadata/fingerprints, `recon` results, and `copy` operations/resume offsets.
`debugtimes` prefixes selected diagnostics with `[HH:MM:SS: module]`, or
`[HH:MM:SS]` for generic messages. Debug output goes to stderr, independently
of action-file logging and silent mode; it does not enter the action log.
Bodies describe the Go implementation rather than OCaml internals.

`timers` measures collecting changes and actual propagation, printing start
messages and elapsed seconds with two decimal places. Unchanged runs have
no propagation timer. Terse/silent suppress timer messages even when debugging
is enabled. With debugging and timestamps, generic timing messages receive
the generic clock prefix. Timing messages never enter the action log
(`ubase/trace.ml:217-255,284-314`, `update.ml:2758-2779`,
`uitext.ml:1103-1107`). Durations and phase decomposition reflect the port's
own execution. Targets: `trace/diagnostics.go`, `session/diagnostics.go`,
`session/session.go`, `prop/prop.go`, `prop/resume.go`.

**C-CLI-22** (P1) `testserver` (alias `testServer`) connects and validates
preferences, then exits before opening archives, checking scan mountpoints,
collecting updates or propagating changes. Its boolean's last value wins:
`false` restores normal synchronization. Connection failures and malformed
root aliases still fail initialization. Terse, silent and contactquietly
suppress connection status. SSH success reports the sorted canonical root
identities. `showarchive` does not print archive hashes in this mode because
archive loading has not occurred. Repeat scheduling, including invalid repeat
values, is bypassed (`uitext.ml:1699-1714`, `uicommon.ml:941-990`). Existing
history remains unchanged, and a later ordinary run retains deletion history.
`listen` is inactive during ordinary local/SSH synchronization; it only applies
to excluded socket server mode (`main.ml:266-277`).

**C-CLI-23** (P2) `prefsdocs` emits native preference documentation as a
TeX fragment on stderr; `prefsman short|full` emits native mdoc fragments on
stdout. Unknown or empty man formats exit 0 without output. Presence of
`prefsdocs`, including `false`, selects generation. Startup priority is
version, prefsdocs, prefsman, then ordinary doc topics. These modes precede
profile loading/state creation and do not evaluate Pkl. Repeated scalar
`prefsman`, `doc` and `ui` options use the last value
(`main.ml:184-220`, `ubase/prefs.ml:635-674`). Native fragments document the
embedded Pkl schema and Go options, rather than OCaml profile syntax.

**C-CLI-24** (P2) `dumparchives` exports the loaded archive for each root
before scanning, then continues synchronization (`update.ml:842-865,2740-2758`).
Each root's state directory receives `ar<diagnostic hash>.unison.dump`; SSH
exports use the server's own `UNISON` directory. First-sync and `ignorearchives`
exports describe an empty archive. Last boolean value wins; connection-only
`testserver` exits before export. Export failure stops synchronization.
Native JSON (`unison-go archive dump v1`) contains sorted entries, properties,
SHA-256 fingerprints and stamp/link metadata; optional base64 fields retain
non-UTF-8 root, path and link bytes. This is a diagnostic format, not an OCaml
archive import/export format. Files are private, streamed to exclusive staging
files and replaced atomically after successful completion. Existing read-only
files and directories fail without replacement; destination symlinks are replaced
without following them. Protocol 0.8.0 adds bounded streamed SSH exports and
requires matching client/server versions.

**C-CLI-25** (P1) Directory roots participate in reconciliation, including
their properties and empty-path archive rows. A missing root can be created
from the other root, including an empty directory; both initially absent roots
remain absent. Established root deletion follows normal `confirmbigdel`
protection; explicitly disabling it permits deletion of the other root.
An unchanged empty directory is not an emptied replica. Older native histories
recover omitted directory-root rows at the next successful checkpoint.
Equal directory properties do not authorize backing up unresolved children.
Root canonicalization resolves a directory physically, or resolves exactly its
parent and retains the final basename (`fspath.ml:263-304`). Missing ancestors
and inaccessible parents fail; symlink traversal precedes lexical `..` cleaning.
Protocol 0.9.0 returns the server's physical root path for subsequent operations,
so remote file paths and archive identity agree. Matching peers are required.
Targets: `replica/canonical_root.go`, `session/root_history.go`, `session.go`.
Executable evidence: `TestDirectoryRootLifecycle`; native regressions also
cover legacy histories and retrying from empty-root history.

**C-CLI-26** (P1) CLI `source` and `include` apply Source-style preference
fragments at their original argument positions (`ubase/prefs.ml:369-524`).
`source` reads the exact filename under `UNISON`; `include` tries that filename
before appending `.prf`. Nested directives use the same state directory,
including `source?`/`include?` for optional opens. Directive filenames support
backslash escapes for spaces. BOM, CRLF, blank/comment lines and surrounding
ASCII whitespace follow the Source parser. Assignment values retain literal
quotes, `#` and additional `=` characters. Unknown and CLI-only assignments,
malformed lines and required-file failures stop initialization with exit 3.
Booleans and integers are validated; profile tri-state values follow Source's
`yes|true`, `default|auto`, or false fallback. Native cyclic includes fail with
a diagnostic rather than recurring indefinitely.
Scalars use the last value. Lists append in file/argument order after the
profile's lists. Unrelated Pkl settings remain intact, and final `fat` overrides
are available before evaluating derived defaults. Named-profile validation and
ordinary default-profile creation precede file actions; early documentation and
version commands bypass them. The same PRF parser is used for whole profiles
and profile conversion.
Targets: `cli/includes.go`, `prefs/prf.go`, and profile loading.
Executable checks: `TestPreferenceFileActions`, `TestPreferenceFileStartup`.

**C-CLI-27** (P1) Presence of `selftest`, including false, skips profile
loading/creation and Pkl evaluation. Named profiles must still exist. The last
boolean controls whether to run tests; false performs ordinary synchronization.
True installs temporary roots when none are supplied and a temporary default
backup directory. `testserver` takes priority over test execution
(`uicommon.ml:1021-1072`, `uitext.ml:1709-1720`).
Before clearing fixture data, require `test` in both raw root strings and the
resolved central backup directories. The native command checks both hosts'
backup directories; Source checks the client's directory (`test.ml:270-285`).
Guard failures exit 3 without starting the fixtures. The native suite reuses the
adapted propagation, backup, link, unsafe-fastcheck and move cases in
`internal/selftest`, adding RPC cases for SSH. It asserts independent contents,
backup versions, tree properties, operation counts and preserved move identities;
failures exit 3 and success prints `Success :-)` and exits 0. Its case list and
progress text are native, not the OCaml suite's exact output. Fixture writes
retain inodes/permissions to exercise update detection. Private case histories
and automatically generated test directories are cleaned on exit; supplied test roots
and backup directories retain the suite's resulting contents.
Protocol 0.10.0 adds host backup-directory resolution and bounded in-place test
fixture streams. Ordinary propagation retains staged, verified replacements.
Targets: `internal/selftest`, profile loading and CLI startup. Executable
checks: `TestNativeSelftest`, `TestSelftestStartup`; native regressions check
refusal, incorrect-result detection, inode retention and malformed-frame recovery.

**C-CLI-28** (P1) `retry=N` permits N additional attempts after completed
propagation failures; zero disables retries and a negative value retries until
success or cancellation. Each ordinary text attempt rescans the configured
path scope, preserving committed history and interactive input. New changes
inside that scope can join a retry. Fatal initialization, archive and UI errors
do not retry. The internal selftest bypasses this text-UI policy, as Source does.
Source: `uitext.ml:1477-1489`, `update.ml:2646-2691`. Checks:
`TestFailedPathRetry`, native bounded retry/cancellation regressions.

**C-CLI-29** (P0) Native archives use an exclusive hard-link lock at
`<physical-archive.db>.lock` during opening/migration, consistent history snapshots and
each checkpoint. Contention or a stale marker refuses with exit 3 before
initial synchronization changes. Locks are released between checkpoints,
including during interactive prompts, like Source's recovery/commit locking.
`ignorelocks` explicitly overrides a marker and removes it on release; this
option can defeat another process's protection. Normal cleanup preserves a
manually replaced marker and releases its own marker on failure. Crash markers
require removal or explicit override. Source: `lock.ml`, `update.ml:1205-1268`,
`update.ml:2738-2749,2865-2907`. The native pair archive is centralized on the
client, so its one lock protects both histories; no Source `lk*` or remote-host
archive lock interoperability is claimed. A lock appearing at a later
checkpoint can fail a run after file propagation; committed history supports
the next recovery run. Checks: `TestArchiveLockLifecycle`, native contention,
override, rollback, invalid-database and replacement-lock regressions.
Legacy canonical-name symlinks resolve to the same physical database lock;
opening or writing through an alias cannot bypass its held/stale marker.
`TestArchiveLockSharedByLegacySymlink` holds a checkpoint through one handle
and refuses another alias.

## 2. Update detection (scan)

**C-DET-1** (P0) The archive stores per path: file → {props, fingerprint,
stamp}; dir → {props}; symlink → {target} (update.ml:61-65). This port
stores per-replica rows in SQLite (see §8).

**C-DET-2** (P0) Absent + NoArchive → nothing. Absent + archive →
Deleted. Present + NoArchive → Created. (update.ml:2053-2071)

**C-DET-3** (P0) File "clearly unchanged" under fastcheck **requires all
of**: same_time (see C-META-2) AND same size AND stamp match
(InodeStamp: inode equal; NoStamp: ok; RescanStamp: never) AND mtime <
scan start (fpcache.ml:236-250, fileinfo.ml:275-291). Inode masked to
0x3FFFFFFF (fileinfo.ml:163).

**C-DET-4** (P0) Not-clearly-unchanged → fingerprint (SHA-256 port of
MD5), compare: equal → props check only + archive stamp/time refresh;
different → Updated(File, ContentsUpdated(fp,stamp)). (update.ml:1812-1843)

**C-DET-5** (P0) `fastcheck` default IS true (`Default` resolves on;
update.ml:1591-1593). `fastcheck=false` → every archived file is
re-fingerprinted. New files are fingerprinted unless `fastercheckUNSAFE`
explicitly selects the exception in C-DET-14.

**C-DET-6** (P1) Props-only changes (perm/owner/group/time within synced
set) produce `Updates(File, ContentsSame)` → status PropsChanged
(update.ml:1740-1750; recon.ml:494-496).

**C-DET-7** (P1) Symlink: same target → NoUpdates; different → Updated
(update.ml:2090-2099). `links=false` → symlink paths produce scan Error
(fileinfo.ml:140-152); `follow` patterns resolve the link target instead
(fileinfo.ml:99-114).

**C-DET-8** (P1) Dir: props compare → perm change flag; children checked
individually. A dir whose only changes are children emits no item
(recon.ml:576-587).

**C-DET-9** (P0) Ignored paths are never visited; their archive entries
are preserved untouched (update.ml:1940-1947). `ignore` && !`ignorenot`
= ignored (globals.ml:255-287); `ignorenot` cannot rescue children of an
ignored parent. Include the empty root in that ancestor check: `Path {}`
ignores the entire tree, and a child exception to `Name *` cannot rescue a
root that is itself ignored. An explicit empty-root exception permits descent.

**C-DET-10** (P1) `path` restricts the run to listed subpaths; archive
rows outside scope are preserved.

**C-DET-11** (P2) Each `mountpoint` entry must exist in the replica or
the run aborts (update.ml:1478).

**C-DET-12** (P2) Scan errors become per-path update errors → Problem
items "[root n]: msg" (recon.ml:450-467).

**C-DET-13** (P1) When scanning the children of a directory matching
`immutable` and not `immutablenot`, an existing archived child retains its
archived version without content hashing. This includes an archived child
directory's entire subtree and archived symlinks, not just regular files.
New or deleted immediate children are still detected. The override matches
the parent directory being scanned; excluding an existing child directory
does not make the parent traverse it. Explicitly selecting a file with
`path` starts detection at that file and bypasses its parent's immutable
rule. Disabling the preference resumes comparison against the retained
archive. Destructive propagation still verifies the expected version;
changes hidden during detection do not approve a changed symlink target,
type, child subtree or synchronized property for deletion. Permission
revalidation uses the selected permission mask; timestamp changes matter
when `times=true`. (`update.ml:1595–1606,1917–2020,3215–3237`.)

**C-DET-14** (P1) `fastercheckUNSAFE` is an opt-in boolean, default false.
Newly discovered regular files, including replacements of another type,
receive a path-and-length pseudo-fingerprint without reading their contents.
The exact root-relative scan path and its spelling participate in the
identity: case-equivalent spellings can therefore differ. Equal
pseudo-identities still require similar
synchronized properties, but can hide differing file contents of equal length.
(`fingerprint.ml:24–29`, `fpcache.ml:265–329`, `update.ml:2076–2089`.)

- Existing archived files retain normal fastcheck rules. Disabling fastcheck
  computes real hashes even with this option enabled. Turning only
  `fastercheckUNSAFE` off does not rehash unchanged pseudo-versions.
- Pseudo-versions persist in both archives after a copy or property update.
  A later rehash treats a real digest as a new content version, even if a file
  was merely touched and its bytes did not change. A successful copy from a
  real version establishes that real version at the destination.
- A pseudo-version cannot validate destination bytes or properties by digest
  equality; the source likewise permits content/property differences in this
  case. Missing, unreadable or type-changed destinations still fail checking.
  Copies from pseudo-sources compare the transferred bytes with the current
  source, rather than treating the pseudo-identity as a cryptographic digest.
  (`copy.ml:45–101,239–263,1290–1311`, `update.ml:3168–3204`.)
- The port records an explicit pseudo marker in SQLite schema 3, separately
  from its fingerprint bytes. Schema-1 and schema-2 upgrades retain existing
  history and xattrs; prior entries default to genuine content fingerprints.

This option intentionally weakens detection for new files. It is not a change
to the default scanner and does not establish that equal pseudo-versions have
equal contents.

## 3. Reconcile

Matrix (recon.ml:556-760). `u1`, `u2` are the two sides' update items at
one path. "Covering" = descendants produce no own items.

| ID | Pri | ui1 | ui2 | Result |
|----|-----|-----|-----|--------|
| C-REC-1 | P0 | NoUpdates | Updates x | propagate 2→1 (covering unless dir w/ PrevDir: then only-props item + children) |
| C-REC-2 | P0 | Updates x | NoUpdates | propagate 1→2 (same covering rule) |
| C-REC-3 | P0 | Absent | Absent | equal: drop both archives |
| C-REC-4 | P0 | Dir,Dir | props same both | no dir item; recurse children |
| C-REC-5 | P0 | Dir,Dir | desc similar after changes | equal (archive fix) |
| C-REC-6 | P0 | Dir,Dir | one side's props changed | propagate props from changed side; recurse children |
| C-REC-7 | P1 | Dir,Dir | both props changed differently | Conflict "properties changed on both sides"; recurse |
| C-REC-8 | P1 | Dir,Dir | `atomic` pattern match | Conflict "atomic directory" (covering) |
| C-REC-9 | P0 | File,File | both ContentsUpdated, same digest, similar props | equal (markEqual both archives) |
| C-REC-10 | P0 | File,File | both ContentsUpdated, same digest, props differ | Conflict "properties changed on both sides" (displayed 'perms') |
| C-REC-11 | P0 | File,File | both ContentsSame, similar | equal |
| C-REC-12 | P0 | File,File | both ContentsSame, not similar | Conflict "properties changed on both sides" |
| C-REC-13 | P0 | File,File | contents differ | Conflict "contents changed on both sides" (Merge when merge cmd configured) |
| C-REC-14 | P1 | Symlink,Symlink | same target | equal |
| C-REC-15 | P1 | Symlink,Symlink | different | Conflict "symbolic links changed on both sides" |
| C-REC-16 | P0 | any other pair (type mismatch, delete-vs-modify, dir-vs-file) | | Conflict "conflicting updates" (covering) |

Status mapping (update2replicaContent, recon.ml:486-520): Absent→Deleted;
File ContentsSame→PropsChanged; File new-type→Created else Modified;
Symlink new→Created else Modified; Dir new→Created, props-chg→
PropsChanged, in-conflict→Modified else Unchanged.

**C-REC-17** (P0) `prefer <root>` resolves only true conflicts;
`force <root>` overrides all differences. Partial prefs
(`preferpartial`/`forcepartial` = `PATHSPEC -> rootspec`) override the
globals per path. Global force takes precedence over global prefer; matching
forcepartial takes precedence over preferpartial. Partial cancellation combines
every associated matching root.
(recon.ml:202-219, 371-378)

**C-REC-18** (P0) `prefer newer|older` compares mtimes; equal mtimes →
no-op (still conflict); Deleted side → only applied on conflicts.
`newer` is valid without `times`; only `older` requires `times=true`,
otherwise the real CLI fails initialization with exit 3. The same rules
apply to force/prefer partials. Root spec = exact root string, or
unique prefix/suffix, or remote hostname prefix; ambiguous → fatal.
(recon.ml:26-108, 383-414)

**C-REC-19** (P1) After direction resolution, `nodeletion`/`noupdate`/
`nocreation` (per root spec) and `maxsizethreshold` (size >= pref*1000,
updates+creations only) demote the item back to Conflict.
Cancellation preferences identify roots; `true` is not a boolean alias for
both roots. Size filtering uses property lengths: regular files use byte
length, directories use 0, and symlinks use the dummy length -1. Thus a zero
threshold blocks file/directory copy items and permits symbolic links.
(recon.ml:317-346, 348-378)

Evidence: `TestTimeDirectionPreferences` has 16 local/SSH checks;
`TestSizeThresholdNodeTypes` independently asserts file/directory absence and
the exact symlink target. Existing atomic-directory `force newer` and
cancellation configuration checks also pass. See `run-vqtjlbeg/` in PARITY.

**C-REC-20** (P0) confirmbigdel (default true): if any requested sync
path was emptied on one side but not the other — batch → message +
Abort + `exit 3`; interactive → y/n, no → `exit 3`. Deleting a file inside
a requested directory does not trigger. (uitext.ml:1241-1263,
uicommon.ml:440-455, recon.ml:783-790)
Only the requested paths (the replica root by default) are compared. A path
that was archived and is now absent counts as emptied whatever its type,
including a regular-file root (update.ml:2069-2071, recon.ml:783-790). A
directory is emptied when its archive had children and it now has no entries
at all (update.ml:1964-1966). Entries matching `ignore` still count as
present, because ignore patterns are applied per child afterwards
(update.ml:1969-1976). A directory whose archived children are all ignored
yields no update unless its own properties changed (update.ml:1969-1976,
2169-2173), so it is flagged only in that case. Transfer temporaries are not
entries (os.ml:125-155). SSH scans carry the directory's entry flag
(protocol 0.13.0 and later).
Evidence: `TestConfirmBigDelIgnoredEntries`, `TestConfirmBigDelRequestedPaths`
and their SSH twins.

**C-REC-21** (P1) Errors under either side produce Problem items;
unresolved conflicts are skipped, not propagated. (transport.ml
dispatch)

Experimental-move rules below are implemented, including native renaming,
common-history relocation and ordered compound copy/delete fallback.

**C-MOVE-1** (P1) With `moves-experimental=false`, leave normal reconciliation
unchanged. When enabled, pair creates and deletes within each replica before
force/prefer/partial overrides. Candidate files must be newly created,
nonempty and genuinely fingerprinted; deleted files use their previous real
fingerprint. Candidate directories must be newly created and nonempty; match
recursive child names/content against the deleted directory's archive.
Ignore property differences when matching directory contents. Symlinks,
empty creations, modified entities and implicit deletions hidden by a type
replacement are not independent candidates (`moves.ml:350-445`).

**C-MOVE-2** (P1) Prefer equal inode stamps for files. Otherwise rank exact
mtime equality plus same parent, exact mtime plus same basename, same parent,
same basename, exact mtime, then any content match. Choose greedily from
remaining candidates; do not retry a pair rejected for conflicts. Stop move
matching after the source's 15-second safety limit (`moves.ml:212-346`).

**C-MOVE-3** (P1) Embed the other row inside `MovedOut`/`MovedIn`, hiding it
from the top-level plan. Keep the old path unless the new path overwrites
another entity; keep a conflicting path when only one conflicts. Neither
two conflicting rows nor merge rows form a move. Apply overrides afterward
to the retained path; timestamp choices use the new contents of `MovedOut`.
Preserve both physical path spellings, accumulated errors, transfer estimates,
and source UI `renamed`/`rnmd dir` labels with new/previous-name annotations
(`moves.ml:144-208`, `recon.ml:30-65,820-835`, `uicommon.ml:221-292,362-425`).

**C-MOVE-4** (P0) Native destination renames use these four cases
(`transport.ml:168-276`):

| Selected source | Selected destination | Native action in destination |
| --- | --- | --- |
| `MovedOut` | unchanged/props-only old entity | old name → paired new name |
| unchanged/props-only old entity | `MovedOut`, paired source absent | paired new name → old name |
| `MovedIn`, paired destination unchanged/props-only | any target | paired old name → new name |
| absent | `MovedIn`, paired source unchanged/props-only | new name → paired old name |

Other cases execute the source's ordered copy/delete subactions as one UI
decision. Stop at the first failed subaction, retaining successful archive
updates. Only cross-device `EXDEV` from an attempted rename selects this
fallback; other failures remain failures. Preserve overwrite/conflict backups,
concurrent-change checks and inode identity when a native rename succeeds.
Audit successful native moves separately from copy/delete fallbacks.

**C-MOVE-5** (P0) Validate the approved source/target snapshots before a
destructive rename and use the existing safe replacement/rollback machinery.
Do not advance history before filesystem success. After success, move the
previous common archive subtree to the new path (or remove the reverted
new path), preserving replica orientation, then apply root properties.
Root-property failure must not discard the completed rename's history.
Directory moves update only root properties: retain old child-property history
so differing child properties propagate on the next sync
(`files.ml:781-934`). Targets: `core/types.go`, `recon/recon.go`, move helpers,
`session/session.go`, `prop/replace.go`, `replica` error transport, `state`.

In Unicode-insensitive mode, Source normalizes a new destination basename to
NFC but applies properties through the original spelling. A decomposed new
basename can therefore fail with exit 2 after the rename; the next sync settles
without repeating it. Preserve this observable failure and completed history.
Protocol 0.6.0 introduced structured `EXDEV`; error text alone must
never authorize a copy/delete fallback.

## 4. Propagation

**C-PROP-1** (P0) Copy: data goes to a temp file
`.unison.<name>[.<hash>].unison.tmp` in the target directory; then the
destination is RE-VERIFIED (checkNoUpdates: still matches its scanned
state) before atomic rename. (files.ml:409-421, os.ml:43-52)

**C-PROP-2** (P0) Action selection: src Deleted → delete dst; both sides
Unchanged/PropsChanged → set props only; else copy. (common.ml riAction
378-385)

**C-PROP-3** (P1) A covering dir creation copies its whole subtree
(recursive); per-path archive rows are written for every copied path.

**C-PROP-4** (P0) Archive advances only after the operation succeeded
and the post-state was re-stat'ed. Failed ops leave the archive row
with RescanStamp (forces rescan) — *pending*.

Each item commits its rows, and its `ops` row when it succeeds, in one
transaction of its own. The archive uses SQLite WAL with `synchronous=NORMAL` on
every pooled connection, so the disk is flushed at checkpoints (about every 1000
WAL pages, and when the archive closes) rather than at every commit. Commits
survive SIGINT, SIGTERM and SIGKILL. Power loss can drop the newest commits of a
run that was still in progress, without corrupting the archive. The next run then
compares both replicas with the older rows:

| Lost commit | Nothing changed since | One side edited since | One side put back to its old archived state |
| --- | --- | --- | --- |
| copy | equal, row restored | conflict | removed copy is copied again |
| update | equal, row restored | conflict | overwritten by the newer version |
| delete | both absent, row dropped | conflict | restored file is deleted again |
| properties | equal, row restored | conflict | newer properties applied again |
| move | equal, rows restored | conflict | moved again |

In the last column the stale row makes that side look unchanged. Upstream does the
same after any crash, because it saves its archives only at the end of a run.
Evidence: `TestLostCommits`, `TestEveryPooledConnectionIsSynchronousNormal`.

Rows can also reach the disk before the files they describe, because local copies
are not flushed one by one. Trusting such a row after a restart would propagate the
empty, missing or old file over the original. Each item's transaction therefore
lists its paths in the `unflushed` table. When a run ends, for any reason short of
being killed, it flushes each filesystem holding a listed path once on each replica
(`syncfs`; `sync` on macOS, which may return early) and clears the list. The archive
records the boot IDs of both replicas' hosts. When either has changed, or a flush
failed, the next run first deletes the listed rows on both sides, so those files
compare as if never synchronized: equal files get their rows back, a missing copy is
made again, and differing files conflict. An edit made after the restart but before
that run therefore conflicts too. After SIGKILL alone the boot IDs match and history
is kept. A failed flush is reported and exits with at least 2; a lost SSH connection
leaves the list for the next run. A disk removed after a killed run, without a
restart, is not detected. This intentionally differs from upstream, which has no
such protection. Evidence:
`TestRestartBeforeFlushKeepsOriginals`, `TestHistorySurvivesWithoutLostData`,
`TestFailedFlush`, `TestFlush`.

**C-PROP-5** (P1) Delete: checkNoUpdates → remove recursively;
unwritable entries get chmod'd first (os.ml:162-192). Archive rows for
the subtree removed on both replicas.

**C-PROP-6** (P1) Stale `.unison.*.unison.tmp` older than 30 days are
deleted during scans (os.ml:125-155, update.ml:2198).

*Known limitation (after a killed run).* Start-up cleanup (`TempCleanup`,
`internal/replica/local.go`; `tempCleanup`, `internal/server/server.go`)
removes only regular files older than 30 days, never directories. A transfer
temp left by a killed run therefore stays, and a killed directory copy leaves
its staging directory permanently. `prop.CommitReplacement`
(`internal/prop/replace.go`) moves the original destination aside under a temp
name when it or its replacement is a directory; a kill between its two renames
leaves the original only under that name, the next run reports a conflict, and
if the original is a regular file older than 30 days, start-up cleanup deletes
it. Upstream writes `DANGER.README` and refuses to start in that state
(`files.ml`). The archive lock is held only while opening the archive and around
each transaction (`internal/state/archive.go`), so two runs of one pair can
overlap; upstream locks for the whole run. `TestQualificationCrashRecovery`
fails for the port. The recovery design is pending.

## 5. Metadata

**C-META-1** (P0) `perms` (default 0o1777) masks synced permission bits:
dst_perm = (src & mask) | (dst & ~mask). `dontchmod` skips chmod.
(props.ml:85, 201, 214)

**C-META-2** (P0) Timestamp values use the reference's floating-point
seconds-plus-fraction conversion and carry a constructor,
`Synced of float | NotSynced of float` (props.ml:464). A scan yields `Synced`
only for a regular file while `times` is on and `NotSynced` otherwise, so
`times` syncs file mtimes only, not dirs' (props.ml:458 doc, 573-578). The
archive records the constructor per entry; the port stores it as
`Props.TimeSynced` (SQLite schema 5 `time_synced`, protocol 0.12.0).
- `similar` (prop-change) is true for any pair when `times` is off. When on,
  two `Synced` values match when their integer-second truncations differ by 0
  or ±1, two `NotSynced` values always match, and a `Synced`/`NotSynced` pair
  never matches (props.ml:498-508). An entry archived while `times` was off
  therefore reports a property change on both replicas for every regular file
  once `times` is turned on. The pair is equal when the two replicas' times
  are within a second (archives are refreshed as `Synced`); otherwise
  "properties changed on both sides" (recon.ml:739-743). A content change on
  one side against such a property change on the other is "contents changed
  on both sides" (recon.ml:747-749).
- `same_time` (fastcheck, C-DET-3) applies the integer-second rule only when
  both values are `Synced`. Otherwise the exact floating-point delta must be
  0 or ±3600s (DST) (props.ml:599-605).
- An archive refresh of an unchanged file replaces the time and keeps the
  entry's constructor (`setTime`, props.ml:1532; update.ml:1808, 1832). A
  completed copy, props update or equal-change mark records `Synced` exactly
  when `times` is on for a regular file (`override`, props.ml:510-514;
  files.ml:687; update.ml:3083-3095). Propagating a time that is `similar` to
  the destination's leaves the destination's time untouched (`diff`,
  props.ml:526; fileinfo.ml:217-218). Native archive renames strip `Synced`
  from the moved subtree while `times` is off (`strip`, props.ml:521-524;
  update.ml:2963-2977; files.ml:793, 847); props-only updates do not strip.
  A props-only update from an unchanged replica (forced direction) carries
  the archived descriptor, so both entries keep the archive's constructor
  even with `times` off; from a changed replica both record that replica's
  scan (files.ml:234-246; update.ml:3066-3095; recon.ml:533-538).
- Schema-4 archives upgrade with every time `NotSynced`, the state of an entry
  recorded without times. The SSH protocol carries the flag per property set
  and the `times` scan policy, so peers older than 0.12.0 fail negotiation.
Writes reproduce the pinned runtime's microsecond truncation; a negative
fractional timeval fails with EINVAL. Local failed transfer temps are cleaned
by the port (C-PROP-1/6), while the reference can retain its private temp.
Remote staging follows C-XFER-1.2 and retains verified bytes for retry; the
negative-time failure comparisons assert each engine's private staging
name, mode and contents separately from the complete user-file tree.

**C-META-3** (P1) `owner`/`group` select synchronized ownership independently.
Disabled identities use -1 and do not participate in comparisons. By default,
known nonzero IDs become user/group names; matching names compare equal across
different numeric namespaces. Unknown IDs and zero remain numeric.
`numericids=true` keeps all identities numeric. Numeric and named variants
remain distinct. Destination account lookup resolves each selected name and
rejects unknown names or a non-root name mapping to zero before changing
properties (`props.ml:280-289,330-390,403,425`). Native SQLite schemas 4 and 5 retain
both the identity variant and observed local numeric ID; schemas 1–3 migrate
without inventing names for historical numeric/ignored rows. Protocol 0.12.0
requires matching Go peers for names and numeric scan/property policy.
`TestIdentityNamespacesSSH` exercises default/false/true numeric selection,
individual files, directory copies and restart over real distinct-user SSH;
server-only NSS fixtures assign the same names different numeric IDs. Native
regressions check ignored/unknown/zero identities, account lookup failure,
wire policy, archive migration and restart. Successful privileged ownership
changes and non-Linux NSS implementations remain unqualified.

**C-META-4** (P1) `xattrs` defaults to false. When enabled, selected extended
attributes on regular files and directories participate in detection,
reconciliation, property-only changes, copying and archives. Symlinks do not
carry xattrs; an explicitly followed link uses the target's attributes.
Attribute names and values are binary-safe, including empty values.
(`props.ml:720–1088`, `props_xattr.c:268–309`.)

- Ignore patterns match attribute names rather than filesystem paths. On
  Linux `user.foo` is matched as `foo`; another namespace uses a leading `!`,
  for example `!security.selinux`. Initial ignore rules exclude `security`,
  `trusted` and `system.posix_acl_*` attributes even when profiles add rules.
  `xattrignorenot` overrides these exclusions. Explicitly selecting
  `!system.posix_acl_*` carries Linux POSIX ACL bytes through xattr sync.
  The pinned C-stub namespace conversion also applies to a literal leading
  `!` in a user attribute name. The `user.!literal` probe makes that set
  appear unsupported: the initial copy omits attributes, and a restart
  attempts a property update that fails with exit 2. Removing that attribute
  and resolving the remaining properties restores normal synchronization.
- Selected attributes absent at the source are removed at the destination.
  Metadata-only updates leave ignored destination attributes untouched.
  A content replacement uses the staged file's attributes; ignored attributes
  are not automatically copied from the old destination.
- Attributes are set after ownership and before final permissions. The
  final selected attribute set is verified, including interactions with chmod.
  Source/destination attribute versions are checked before replacement;
  errors do not advance the corresponding archive version.
- The port stores deterministic selected attribute sets introduced in SQLite
  schema 2. Schema 3 added pseudo-fingerprint provenance; schema 4
  preserves named ownership; current schema 5 additionally records whether
  each time is synchronized (C-META-2). Schema-1/2/3/4 upgrades are
  transactional and retain existing entries and xattrs.
  SSH protocol 0.12.0 carries these
  values and their selection policy; older peers fail negotiation.

The pinned Linux build's separate `acl` interface reports native ACLs
unsupported (`props_acl.c:174–213`); POSIX ACL xattr selection above is the
working Linux path. Resource forks remain outside the Linux scope. This does
not establish non-Linux ACL behavior, successful privileged namespace writes,
or every filesystem's xattr support/error behavior.

## 6. Patterns (PATHSPEC)

**C-PAT-1** (P0) Forms: `Name glob` (basename any depth), `Path glob`
(whole path; leading `/` rejected), `BelowPath glob` (path + all below),
`Regex re` (raw). (pred.ml:61-99)

**C-PAT-2** (P0) Glob: `*`, `?`, byte character classes, brace alternatives
and backslash escapes. Expand braces before parsing the complete alternative.
At component start, wildcards/classes exclude dot and slash; a leading star
before a literal dot requires a nonempty prefix. Character classes exclude
slash throughout and reversed range endpoints are swapped. Preserve the
`Beg`/`BegAny`/`Mid` transitions, including literal characters after a star.
Trailing `/` is not a dir marker (`rx.ml:718-834`).

**C-PAT-3** (P1) Split the last ASCII-space-delimited ` -> ` for associated
values (merge, preferpartial and other mapped preferences), with virtual
padding around the clause so an empty explicit value is retained. Bare arrows
remain part of a pattern. A clause without a separator has no associated
value; it still participates in normal matching, but not in association lookup
or associated-value validation. A matching partial direction predicate with no
matching association fails reconciliation with exit 3 before propagation;
an unmatched plain clause remains inactive. Preserve Source's ASCII whitespace trimming
and exact type prefixes. Ignorecase folds both pattern and path
(`pred.ml:61-108,120-140,168-184`, `case.ml`).

**C-PAT-5** (P0) `Regex` uses Source's whole-path byte grammar, including
alternation, groups, repetition, byte classes, single-character collating
elements and line anchors. Dot includes newline. Classes do not interpret
backslash escapes; reversed ranges are swapped. Outside classes, only Source's
listed metacharacters may be escaped. Reject unsupported POSIX classes,
Go/PCRE group extensions, shorthand escapes and malformed repetitions before
scanning. Retain Source's mandatory first atom and tagged-integer arithmetic.

Keep large repetition counts symbolic, rather than expanding work by count.
Use Source's cached derivative/empty-match rules when Go's engine cannot
represent a valid expression or when line anchors have Source-specific behavior.
`BelowPath` descendants include newline bytes. Rules remain fixed and matching
caches are synchronized for local/SSH consumers
(`ubase/rx.ml:95-145,196-315,610-716`).
Protocol 0.10.0 rejects peers with the previous scan/matching semantics.

**C-PAT-4** (P1) On Linux, case-sensitive names compare as bytes.
With `ignorecase=true`, `unicode` defaults to true and uses the normalization
tables shipped in v2.53.8: canonical decomposition, combining-mark ordering
and its pinned case mappings. Supplementary characters remain unchanged;
`ß` does not fold to `ss`. `unicode=false` folds Latin-1 uppercase bytes
without decoding UTF-8. Patterns operate on the resulting bytes, so `?`
matches one byte, including when a Unicode character spans several bytes.
Unicode-insensitive scans reject malformed UTF-8, surrogates, NUL and BMP
FFFE/FFFF as per-path problems. New Unicode-insensitive filenames use the
source's composition routine; existing physical spellings are preserved.
(`case.ml:20–157`, `unicode.ml:775–1058,1455–1589,1823–1855`,
`ubase/rx.ml`.) macOS-specific Unicode-sensitive mode is not established by
the Linux lane.

The Go tables are generated from hash-pinned upstream sources with
`python3 scripts/generate_unicode.py | gofmt`; normal runtime use needs
neither the reference checkout nor OCaml. The port's SSH protocol preserves
arbitrary POSIX filename and symlink-target bytes using escaped strings,
including its reserved prefix. Protocol version 0.10.0 requires matching
client/server versions before synchronization.

## 7. Transfers / remote (later slices)

**C-XFER-1** (P1) Local file data is copied in process. `rsync=true` (default
`false`) runs the installed `rsync` once per file instead.

**C-XFER-5** (P1) SIGINT or SIGTERM abandons the current local or SSH copy and
starts no further items. Completed items stay in the archive, the summary counts
the items not started and ends with `Terminated!`, and the exit status is 3.
During update detection the run ends without propagating. A second signal kills
the process. Evidence: `TestInterruptParity`, `TestCancelStopsPropagation`.

Interrupted-transfer subcontracts (v2.53.8 `src/copy.ml:144–204,
973–1019,1044–1078,1121–1158,1275–1320`):

- **C-XFER-1.1**: Local copies bypass `copyprog` and `copyprogrest`.
  A remote full copy uses `copyprog` when nonempty, the threshold is
  nonnegative, and the source has at least `max(1, threshold * 1000)` bytes.
  Updating an existing regular file uses the built-in path; explicit full
  copies, including merge inputs/results, retain full-copy semantics.
  Nonempty retained staging files select `copyprogrest`. Program arguments
  are split on whitespace, followed by the source and destination specs;
  remote specs use `[user@]host:absolute-path` (IPv6 hosts are bracketed).
  Like the reference, external copy specs omit the SSH port. The resulting
  length and fingerprint determine success, including after a nonzero exit.
- **C-XFER-1.2**: Preserve interrupted remote staging data across processes.
  A complete file matching the approved fingerprint needs no retransmission.
  The built-in transfer reuses a prefix only when it is at least 1 MiB,
  shorter than the source, and independently hashed prefix contents agree.
  Resume at that offset; discard invalid/short prefixes and transfer afresh.
  Recheck the complete staging and source fingerprints, apply properties,
  revalidate the live destination and replace it before updating archives.
  Successful replacement removes the staging name. Partial writes refuse
  symlinks and changed prefix lengths; ordinary temporary-file writes remain
  exclusive and retain their previous failure cleanup behavior.

Target: `internal/prop/resume.go`, `replica.PartialName`, local partial/range
operations in `internal/replica/partial.go`, and the SSH/server range and
retained-write operations. Stable names include both root and complete
destination-path hashes, including when long basenames are truncated.
`TestExternalCopyResume` and `TestBuiltinCopyResume` exercise both real CLIs;
focused propagation, replica and server tests inject invalid prefixes,
incomplete programs, write interruption, symlink staging and wrong offsets.
This does not establish every transport failure or cross-version staging format.

**C-XFER-2** (P1) Remote roots `ssh://` spawn the same binary via
`-server` over OpenSSH pipes (system `sshcmd`, `sshargs`, `servercmd`,
`addversionno`). Socket mode out of scope. IMPLEMENTED with a new
wire protocol (an encoding/gob stream; see internal/replica/wire.go —
no legacy marshalling compatibility, per plan scope).

Root paths follow `clroot.ml` `parseUri`: `ssh://host/path` is relative to
the home directory on the host, `ssh://host//path` is absolute, and
`ssh://host` (or `ssh://host/`) is the home directory. The server changes to
`$HOME` when it starts, as `remote.ml` `beAServer` does, so the relative
forms do not depend on where the remote shell starts it; with `HOME` unset
it reports that and serves from its current directory.
`TestSSHRootPaths` compares the four forms with upstream v2.53.8.

An omitted `servercmd` sends the program's own bare command name (the base
name it was run as), which the login shell on the host resolves on its
`PATH`. Upstream sends its compiled-in name `unison`; the two agree when the
port is installed as `unison` (`TestSSHDefaultServerCommand`). A host that
answers with the OCaml server, with other output, or with nothing fails the
connection with exit 3 and a message that names the remote command and what
it sent (`TestSSHReferenceServerIsRejected`).

`sshargs` uses the pinned source's `Util.splitIntoWords` rules: only ASCII
spaces separate arguments, backslash consumes the next byte literally, a
terminal backslash is discarded, and quote characters have no grouping role.
Tabs/newlines remain argument bytes. In particular `LogLevel\ ERROR` forms
one argument, while `'LogLevel ERROR'` retains its quotes and splits at the
space (`remote.ml:1825-1858`, `ubase/util.ml:480-500`).

A configured `servercmd` is command text: append the version suffix and
` -server`, then apply the same space/backslash splitting before passing its
arguments to SSH. SSH's remote shell subsequently interprets the text, including
quotes and conditions. A path containing spaces therefore needs explicit
remote-shell quoting. Custom SSH wrappers receive user/port arguments, host,
`-e none`, `sshargs`, then the split command arguments in Source order.

`addversionno=true` appends `-X.Y` to configured command text or the default
server executable before argument splitting,
using the client application's version rather than the independent wire
protocol version. Missing suffixed executables fail connection setup with
exit 3 before replica changes. Client version, log headers and this suffix
share `internal/version`; the protocol handshake still requires matching
wire versions. This closes D-10. Targets: `replica/ssh.go`, `version/version.go`.
**C-XFER-3** (P2) Backups (`backups`, `backuploc`, `backupdir`,
`backupprefix`, `backupsuffix`, `maxbackups`, `copyonconflict`).

Backup subcontracts (v2.53.8 `src/stasher.ml`; required checks live in
`test/parity/upstream_backups_test.go` and `upstream_test.go`):

- **C-XFER-3.1**: `backup` selects overwritten/deleted objects and
  `backupnot` excludes them. Creation alone needs no old-version backup.
  Preserve files, directories and symlink targets on the overwritten host.
  (`shouldBackup`, `backup`, lines 66–68, 397–448.)
- **C-XFER-3.2**: `backupcurr`/`backupcurrnot` stash successful synchronized
  contents, not unresolved conflicts; identical file/link backups do not
  rotate. (`backupPath`, `stashCurrentVersion`, lines 360–390, 452–475;
  `files.ml:423,561`; `update.ml:3006`.)
- **C-XFER-3.3**: version zero is the original relative name centrally and
  prefix/name/suffix locally; rotation retains indices zero through
  `maxbackups` inclusively. Central parent type changes rotate the obstructing
  object. Local backup names/directories and legacy `*.unison.bak` are ignored
  by subsequent scans. (`makeBackupName`, `backupPath`, lines 273–390;
  `addBackupFilesToIgnorePref`, lines 220–245.)
- **C-XFER-3.4**: central directory precedence is `UNISONBACKUPDIR`, then
  `UNISONMIRRORDIR`, then `backupdir`, then the host's Unison state directory.
  Environment overrides are selected by presence: an empty backup-directory
  value canonically selects the working directory and suppresses later
  choices. Only an absent variable falls through to the next preference.
  `$VERSION` must occur in the naming preferences. Deprecated `backups`
  translates to local `backup = Name *`, conflicts with explicit backup
  predicates, and fails for two local roots in this baseline because
  initialization translates twice in the same process.
  (`backupDirectory`, `translateOldPrefs`, `backup_rx`, `initBackups`,
  lines 109–119, 146–156, 198–218, 523–537.)

Target: `internal/session/backup.go`, backup settings and action integration
in `internal/session/session.go`, `internal/replica/backup.go`, and the
`backup` SSH request in `internal/replica/{ssh,wire}.go`/`internal/server`.
Failure safety is additionally checked by `TestBackupFailurePreventsOverwrite`
and `TestBackupCopyFailureCleansPartial`. These do not establish every possible
backup history, metadata combination, or filesystem fault.
**C-XFER-4** (P2) `merge` command integration.

Reference: pinned `src/globals.ml:305–307`, `src/files.ml:1071–1106,
1133–1452`, and `src/uitext.ml:812–835`. Observable requirements:

- Select the path's command with the value-carrying `merge` predicate. Run
  the external program locally, with local temporary copies of both inputs,
  including when the other replica is remote. The local root comes first
  when the roots must be swapped to provide a local working directory.
- Substitute shell-quoted filenames for `CURRENT1`, `CURRENT2`,
  `CURRENTARCHOPT`, `CURRENTARCH`, `NEW1`, `NEW2`, `NEWARCH`, then `NEW`
  (an alias for `NEW1`); substitute `BATCHMODE` with `batch` in batch mode
  or the empty string otherwise, and `PATH` with the quoted relative path.
  Missing `CURRENTARCHOPT` expands to empty; a required missing
  `CURRENTARCH` fails before execution. The archived content comes from
  the previous common fingerprint's current-version stash.
  `CURRENTARCH` names that writable stash, even though upstream first makes
  a separate working copy. A command's edits to it participate in subsequent
  backup rotation; it is not an isolated scratch input.
- Capture command output and show it before confirmation and result
  validation. Batch always accepts the confirmation. Otherwise
  `confirmmerge=true` prompts `Commit results of merge?`, accepting `y`
  or `g` and rejecting `n`; false accepts without a prompt. Rejection
  fails the merge without copying temporary results back.
- One `NEW1` output requires exit zero and becomes both replicas and the
  common archived content. Two equal outputs become the common content
  even after a nonzero exit. Two unequal outputs with exit zero use the
  first for both replicas and the archive; with nonzero exit they update
  the replicas separately without establishing a new common archive.
- Without output files, unchanged inputs fail. Equal modified inputs, or
  just one changed input, become common content. Two different modified
  inputs require exit zero and use the second input. One remaining input
  after deletion of the other requires exit zero and becomes common
  content. Deleting both inputs fails. Other output combinations reach
  upstream assertions: exit 3, retaining `.unison.merge1-<name>`,
  `.unison.merge2-<name>` and any produced output/working-archive files.
  These diagnostic names are not normal transfer staging names and can be
  synchronized on the next run. `keeptempfilesaftermerge` likewise retains
  the working results and outputs on normal completion.
- Copy results back through normal verified copy/replacement operations,
  preserving each replica's applicable properties and backup behavior;
  advance the corresponding archive only after successful replacement.
  Remove merge temporary files on normal completion, rejection and transient
  failure unless `keeptempfilesaftermerge` is set; fatal invalid-output cases
  and fatal confirmation-input errors retain diagnostics as described above.
  Preserve concurrent-change checks.

Target: `internal/session/merge.go`, reached from `propagateItem`, uses the
existing replica and verified replacement operations. Backup naming is shared
through `replica.BackupPath`; each archive row advances only after its replica's
successful replacement. Cancellation terminates the command's process group.
`keeptempfilesaftermerge` is in the Pkl schema with regenerated bindings.

Evidence: `parity-results/run-wk7s1g7o/` has all 30 `TestMergeParity` local/SSH
cases, eight reference/port merge PTY cases, configuration merge probes and
SSH `rpc-merge` passing. `internal/session/merge_test.go` additionally checks
backups, concurrent edits, cancellation, rejection, quoted paths and failure
between replica replacements. Affected package race tests pass. This does not
claim every external program, metadata combination or filesystem fault is tested.

## 8. Intentional differences (approved by plan, pending user sign-off)

| Rule | Reference | This port |
|------|-----------|-----------|
| D-1 | `~/.unison/*.prf` | Reads PRF and native Pkl. Default creation and same-name suffix precedence favor Pkl. |
| D-2 | `~/.unison/ar<md5>` marshalled OCaml | `<stateDir>/db/ar<sha256-8>.db` SQLite WAL, per-replica rows |
| D-3 | MD5 content fingerprint | SHA-256 |
| D-4 | in-process rsync algorithm (`rsync` pref, default true) | no delta transfer; `rsync` pref (default false) selects the installed executable for local copies |
| D-5 | socket server + unison protocol | SSH `-server` + new gob wire protocol (`internal/replica`) |
| D-11 | remote copy via rsync algorithm over marshalled protocol | chunked binary file transfer (256KiB frames); `rsync` pref applies only local↔local |
| D-6 | `-repeat` loops in-process | foreground daemon loop (plan §6): immediate sync, then serialized runs triggered by watcher notifications (debounced), `repeat` poll, `watchScanInterval` rescan; events schedule scans only |
| D-7 | — | new prefs: `daemon`, `watchBackend` ("fsnotify"\|"watchman"\|"none"), `watchScanInterval` (camelCase signals "new"; CLI also accepts lowercase spellings) |
| D-8 | Unison temp-file name `.unison.<n>.unison.tmp` | same convention with an unpredictable random suffix; exclusively created |

D-8 known limitation: transfer temps and staging directories left by a killed
run are not removed by start-up cleanup; see C-PROP-6.

D-9 is retired: `ssh://host/path` is relative to the remote home directory
and `ssh://host//path` is absolute, as in the reference (C-XFER-2). A
profile written for the earlier absolute single-slash reading needs the
second slash.

D-10 is resolved: `addversionno` now selects an application-version-suffixed
remote executable, independently of wire compatibility (C-XFER-2).

D-1 retains native configuration syntax, while default-file persistence now
follows the reference lifecycle. Fallback invocation creates `default.pkl`
with mode 0600 and an amendment of a content-addressed embedded schema before
root validation. Command-line values are not saved. A later `-i` can select
the file and load user edits. Existing profiles are not replaced. Creation
failure is fatal; explicitly naming a missing `default` profile still exits 1
without creating it (`uicommon.ml:1021-1040,1205-1210`). Local/SSH CLI tests
and Pkl persistence regressions exercise this behavior.

Existing PRF profiles load directly, including nested directives (C-CLI-26).
Permanent ignores append assignments to PRF profiles. The converter emits
native Pkl and expands imports. `TestPRFProfileLoading` compares default, named,
exact-file, chooser and malformed-profile cases with upstream v2.53.8.

The native manual, preference documentation, archive JSON diagnostics and
built-in selftest corpus are native formats/implementations (C-CLI-21/23/24/27).
Selftest additionally validates the remote host's resolved backup directory
before clearing fixtures; Source's guard validates only the client's. This
stricter developer-test refusal does not change ordinary synchronization.

Concrete adoption choices are recorded in [SCOPE-AUDIT](SCOPE-AUDIT.md).
For D-1, PRF profiles can be used as-is or converted with `prf-to-pkl`. Keep
the sibling schema when moving a converted profile. For D-2/3, start
independent native history and reconcile actual replicas; copying OCaml
archives into the state directory cannot import history. Native schema
upgrades and validated path-alias relocation are separate from OCaml reuse.

For D-4/5/11, install local rsync and matching Go SSH peers, reachable on
the host's `PATH` under the client's command name or named by `servercmd`,
and expect full-frame remote transfers. Remote Source deltas and `xferbycopying` content-reuse hints are
not implemented. Native propagation and copy programs are serialized, so
positive `maxthreads`/`copymax` bounds are respected without Source's
parallel throughput; nonpositive `copymax` scheduling is unqualified.
Deprecated `stream`/`halfduplex` preferences do not switch the private
framed protocol. Bandwidth, throughput and content-reuse inode behavior
can differ. Users needing those Source transport properties should retain
upstream. Socket transport remains excluded; `killserver` does not change
the normal SSH connection-cleanup lifecycle.

For D-6/7/8, run the native scheduler in the foreground, qualify optional
watchers separately and avoid depending on private staging-counter values.
Native archive dumps and checkpoint locks live with the centralized client
pair history, rather than providing per-host Source archive tools. These
choices describe consequences for user review; pending acceptance is not
recorded as approval or used to stop independent implementation/validation.

## 9. `.prf` → Pkl mapping

Both loaders produce the same internal profile model. PRF booleans and
integers become typed values. Tri-states use `"true"`, `"false"`, or
`"default"`. Repeated scalar assignments use the last value, and repeated list
assignments preserve order. The converter quotes strings and writes lists
such as `ignore = new Listing { "Name x" }`. It maps `root` to `roots` and
uses the schema's property names for aliases (C-CLI-9).

Run `go run ./cmd/prf-to-pkl INPUT.prf OUTPUT.pkl` with Pkl installed.
The converter resolves imports from the input directory. It emits only
explicitly assigned properties so defaults still come from the native schema.
Unknown or malformed preferences, values outside the Pkl schema's constraints,
and strings with invalid UTF-8 fail conversion. An existing output is preserved.

## 10. Preference inventory

Current inventory: 106 upstream public help names, 118 native canonical CLI
registrations, 19 aliases and 102 generated profile fields. The Pkl schema
defines native profile types/defaults; CLI-only commands remain outside it.
The older 86-preference extraction in PARITY is historical, not the current
complete inventory. [SCOPE-AUDIT](SCOPE-AUDIT.md) maps public surfaces and
indirect/non-selector consumers to behavior, evidence or explicit limits.
Source-private negotiation preferences are not public CLI options.
`TestConfigInventory` proves every profile field has an explicit probe;
it does not prove every behavior of every option combination.

## Review corrections

**R01** — C-REC-8/16: changed descendants retain a directory update, so deleting or replacing that directory conflicts with concurrent subtree changes; atomic directories cover both sides' child changes.

**R02** — C-DET-12/C-REC-21: root scan errors cover the entire replica, preserve unknown descendants and archive rows, and never count as evidence of an emptied root.

**R03** — C-PROP-1/4: verify temporary content and the surviving source against the detected fingerprint before rename; archive subtree copies using that same verified version.

**R04** — C-PROP-1/5: destructive operations compare file fingerprints and every scanned descendant, so preserved size/mtime/inode and unchanged directory metadata cannot conceal concurrent edits.

**R05** — C-PROP-4: metadata-only actions verify the expected destination before changing properties and verify its content again before advancing archive state.

**R06** — C-PROP-1/6: local and server streams exclusively create random-suffixed temps; rsync reserves one first; symlink creation does not unlink a pre-existing temp; failed transfers clean up reserved temps.

**R07** — C-DET-1/C-PROP-5: archive subtree deletion matches literal path components, including SQL wildcard characters, Unicode and case, and affects only the selected replica.

**R08** — C-DET-10: path preferences must be root-relative and contain no parent components; validate both profile loading and direct local/remote scan requests before filesystem access.

**R09** — C-REC-17/18/19: all global and partial direction/cancellation values must uniquely identify a root, with keyword and time requirements validated before scanning, even for unmatched patterns.

**R10** — C-XFER-2: early stream close kills the incomplete protocol session and releases its mutex, allowing failed requests and connection cleanup to finish.

**R11** — C-DET-1: root-pair archive identity is order-independent; legacy ordered archives are reused and replica rows map to the current argument order without changing display directions.

**R12** — C-REC-17/C-PROP-2/4: force can select an absent or unchanged source; choose deletion by source type and archive its actual detected digest and metadata rather than an absent update item.

**R13** — C-DET-9: archive scope excludes every descendant of an ignored ancestor, including explicit subpath scans; ignorenot cannot rescue a child of an unvisited parent.

**R14** — C-PROP-1/3/4/5: build directory replacements completely before changing the destination, verify both snapshots, retain incompatible old types through rename, and advance subtree archives only after installation.

**R15** — C-DET-2/10: an absent requested file/directory is eligible for creation/deletion; present dangling followed links remain scan failures. C-CLI-25 supersedes the original missing-directory-root restriction.

**R16** — C-DET-9/10/C-REC-1/13: ignorecase pairs logical names across replicas while preserving physical path spelling, case-only rename history and scoped scans; local name collisions cover their complete subtrees.

**R17** — C-META-1: replacement-file permissions merge synced source bits with the previous destination's unsynced bits, independently of the temporary file creation mode and umask.

**R18** — C-META-1/3: translate Unix sticky/setuid/setgid bits into Go FileMode flags, and apply chmod after ownership so chown cannot clear requested set-id bits.

**R19** — C-PROP-3/5/C-META-2: build children before making directories read-only, finalize deepest-first, keep modification-time synchronization file-only, and temporarily permit removal of read-only directory contents.

**R20** — C-DET-7/C-PROP-1: carry explicitly followed physical targets across the wire, propagate into those targets, and verify complete followed subtrees without changing user path-containment rules.

**R21** — C-CLI-7/C-DET-2: retain the empty-path node for file-root pairs, allow file-root creation/deletion. C-REC-20 applies confirmbigdel to a deleted file root as well. C-CLI-25 extends root tracking and guarded deletion to directory roots.

**R22** — C-PROP-6/C-DET-9: transfer temps and their descendants never authorize user-file reconciliation, regardless of age or archive scope; scanning and watchers share the naming convention.

**R23** — Plan section 6: removing or renaming a watched directory invalidates its cached subtree and descriptors; a later directory at the same path must register fresh recursive watches.

**R24** — Plan section 6: Watchman startup waits for watch-project and subscribe acknowledgement, reports actionable errors synchronously, bounds startup/reconnect attempts and preserves buffered notifications using one decoder.

**R25** — Plan section 6: fresh-instance/recrawl warnings emit Stale even with no files; protocol errors terminate the stream and reconnect; stderr diagnostics never contaminate JSON responses.

**R26** — Plan section 6/C-DET-7/8: Watchman events cover regular files, directories and symbolic links, retain returned watch/relative roots, and exclude transfer temp basenames at every depth.

**R27** — C-XFER-2: subprocess stderr writes and transport-error snapshots share a mutex, while diagnostics retain only the configured trailing byte count.

**R28** — C-CLI-2/3: flags and profile overrides share integer parsing for decimal/leading-zero decimal, explicit octal/hex/binary, signs and OCaml-style underscores; malformed literals fail during argument parsing.

**R29** — C-XFER-2: ENOENT/EACCES remote responses support both standard filesystem predicates and errors.Is while preserving diagnostics.

**R30** — C-REC-17/18/19: valid raw root spellings, including symlink aliases, identify the same replica for direction validation and global/partial cancellation as their canonical paths.

**R31** — C-DET-1/C-PROP-4: if older builds created independent archives for both root orders, preserve both and fail before modifying replicas instead of silently selecting a potentially stale history.

**R32** — Plan section 6: when fsnotify cannot watch part of a newly created directory tree, the backend emits Stale with the cause, which the daemon logs before a full rescan.
