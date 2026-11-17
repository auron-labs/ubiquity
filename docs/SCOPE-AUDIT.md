# Public-surface audit

Audit of TODO §6 against Unison v2.53.8, commit
`36bdb88f96477d121d5d7b49a93fc5e316b6534c`, updated 2026-10-27.
Final full-run qualification is complete: `run-dzmi39x3` has 1,670 passes and
no failures/skips/incomplete checks, runner exit 0. This document records
behavior, evidence and acceptance choices; pending choices are not user approval.
Later runs, defects and limits are in [STATUS](STATUS.md).

## Inventory and evidence

The pinned executable lists 106 public option names in `-help`. Every one has
a native CLI registration or alias. After removing private/invented names, the
native parser has 118 canonical registrations and 19 aliases, including native
extensions and GUI options accepted by the text executable. These counts
measure parsing, not behavior. `TestRejectPrivateOptions` checks refusals for
17 private or invented spellings through both executables.

`TestConfigInventory` accounts for all 102 generated profile fields: 98 shared
preferences, native `interactiveIgnore`, and three scheduler extensions.
`TestConfigParity` and `TestConfigSSHParity` are lifecycle probes. Consumer
tests below and [UPSTREAM](../test/parity/UPSTREAM.md) establish their narrower
behavioral claims. Reference selftests establish reference health only; native
selftests execute the shared source-derived corpus independently.

| Surface | Contracts and executable evidence |
| --- | --- |
| Root/profile arguments, repeated roots, scalar/list precedence, FAT defaults, fallback profile creation | C-CLI-1/6/10/26; configuration, default-profile, profile/PTY and file-action tests |
| Help, manual, aliases, validation, unknown/removed options, early exits | C-CLI-2/7/22–28; help/documentation, auxiliary startup and private-option comparisons |
| Reconciliation, propagation, metadata, backups, merges, move identity, interrupted transfer recovery | C-DET/C-REC/C-PROP/C-META/C-XFER; local/SSH differential scenarios, upstream fixtures and fault probes |
| Exit codes, terminal input, colors, signals, diff/pager, logs and diagnostics | CLI/PTY, output, logging, debug/timer and lifecycle comparisons |
| Archive initialization/reversal, canonical identities, old path relocation, ignore persistence, locking | C-CLI-18/19/24/25/29; identity, root, ignore and lock tests plus state/session regressions |
| Environment precedence and presence versus empty values | UNISON/HOME startup, host identity, backup-directory, terminal, color and pager tests |
| Repeat/retry and native watchers | C-CLI-28 and scheduler contracts; retry fault injection, cancellation and daemon tests; native scheduler options are port evidence |

The environment audit covers `UNISON`, `HOME`, `UNISONLOCALHOSTNAME`,
`UNISONBACKUPDIR`, `UNISONMIRRORDIR`, `EMACS`, `TERM`, `NO_COLOR` and `PAGER`.
Pkl executable/cache settings belong to the native profile implementation.

## Findings and resolutions

| Finding | Result and evidence |
| --- | --- |
| Ordinary default-profile creation | Creates the Pkl fallback before root validation, preserving existing files and excluding CLI values. Explicit missing profiles refuse. Ten local/SSH startup checks; full run `run-7wfl1m_a`. |
| Raw server command and SSH argument boundaries | Source command text, suffixing and splitting are implemented, with a quoted native executable default. Twelve real SSH launch checks and subsequent full runs. |
| Help/manual and parsing | Source early help and refusal semantics, native eleven-topic manual and annotated Pkl schema. All 56 help/topic comparisons; full run `run-1rw2rpn_`. |
| Auxiliary commands | Connection-only diagnostics, native preference docs/dumps, ordered source/include fragments and native selftest are implemented. File actions: `run-1dbw477s`; shared selftest corpus: `run-b9vi8ma8` (1,596 checks). |
| Legacy history relocated before canonical upgrade | Explicit aliases derive old path candidates; metadata validates identity/orientation and ambiguity refuses. Eight unit cases and 56 identity CLI checks; full run `run-81216ois`. Changed pre-upgrade SSH addresses and opaque aliases not encoding old paths remain unqualified. |
| Pattern and fractional timestamp consumers | Source grammar and direction lookup, floating-point comparisons and pinned-runtime writes are implemented. Full runs `run-2f4hvyh_` and `run-tvum6ckk`; negative-time staging differences are asserted separately. |
| Empty environment variables | Presence-aware state, backup and startup behavior is implemented. All 26 new executable comparisons; full run `run-5qntzq2w`. |
| Directory roots and physical paths | Root properties, empty/missing roots, guarded deletion, physical canonicalization and omitted-root history recovery are implemented. All 44 lifecycle cases and full runs `run-1dbw477s`/`run-b9vi8ma8`. The earlier guard regression is retained in `run-hsdor14t`, not counted as passing evidence. |
| Retry | Commit `d714a53`: ordinary retries rescan all configured paths, preserve history/input, and bound or cancel attempts. Ten real SSH fault comparisons and native race regressions. Interrupted `run-84s7n3so` remains incomplete. |
| Named/numeric identities | Commit `55186b0`: name comparison/mapping, numeric fallback/zero safety, ignored identities, schema-4 migration and protocol 0.11.0. All 85 focused ownership/upstream checks pass, including 24 namespace cases. Four name-mode cases fail against the earlier binary. |
| Archive locking | Commits `d3cadf8`/`f6b92ae`: short leases, stale-lock refusal, override/removal, replacement-safe cleanup and shared physical-database locks through legacy symlinks. All 68 focused lock/identity checks and final full run pass. Both alias refusals fail against the earlier binary. One client-side pair lock replaces Source's per-host locks. |
| Private/invented CLI options | Commit `24589b0` rejects Source-private negotiation values and nonexistent compatibility names publicly. All 62 private-option/manual-topic checks pass, including 34 new refusal checks; final full run includes them. |

Historical run counts and exact source fingerprints are in
[PARITY](PARITY.md) and retained reports. A past passing run does not qualify
later source changes. Retry/locking run `run-esumcy5d` completed with 1,610
passes and no failures/skips/incomplete checks, runner exit 0. Ownership run
`run-lhudgfgx` has 1,634 passes; private-option run `run-s7vwx_1w` has 1,668.
The final physical-lock run `run-dzmi39x3` has 1,670 passes; all have zero
failures/skips/incomplete and actual runner exit 0. The final run's 233 inputs
match commit `f6b92ae` and its retained image. Final documentation changes
do not change these execution inputs.

## Consumer audit for preferences without direct field selectors

Searching generated-field selectors is a lead, not proof of missing behavior.
The runtime audit includes both `cmd/` and `internal/`, plus Pkl evaluation.

| Preference | Actual consumer or scope consequence |
| --- | --- |
| `fat` | Pkl-derived defaults and CLI override preparation; FAT/default precedence is exercised. |
| `acl` | The pinned Linux native ACL interface reports unsupported (`props_acl.c:174–213`). Selected Linux POSIX ACL xattrs are implemented and compared under C-META-4. Other native ACL interfaces remain unqualified. |
| `rsrc` | macOS resource-fork behavior is outside the declared Linux scope. Accepting a tri-state does not establish resource-fork synchronization. |
| `height`, `expert`, `showprev` | GUI preferences; Source's text executable accepts them. GUI behavior is excluded (`uicommon.ml:63`). |
| `killserver` | Source always terminates SSH servers; its configurable distinction concerns excluded sockets (`remote.ml:2301–2315`). Native SSH closes its server on connection cleanup. |
| `maxthreads`, `copymax` | Native propagation and external-copy invocation are serialized. Positive maximum limits are respected without Source's parallel throughput; no nonpositive `copymax` scheduling equivalence is claimed. |
| `stream`, `halfduplex` | Source's deprecated wire/flow-control choices do not select a second native protocol. Native matching peers use serialized framed requests. See D-5/11 below. |
| `xferbycopying` | Source's remote content-reuse hint is not implemented by the native full-frame transfer. This is an explicit bandwidth/inode-reuse consequence of D-11, separate from tested experimental moves. |
| `watchBackend`, `watchScanInterval` | Consumed by CLI scheduling in `cmd/unison/main.go`; native extensions, with separate watcher evidence. |

Source's internal negotiated preferences are not public CLI controls. Native
peer negotiation owns its own derived values. The removed `rootsname`,
`numericids2`, `watchinterval`, `retrydelay` and `maxdelay` registrations were
not public Source preferences; Source's similarly named retry constants are
not configurable options.

## Acceptance choices to present

The plan selected Pkl, SQLite/SHA-256 and a private SSH protocol. For each
choice below, users can adopt the documented native workflow or retain the
upstream executable where the consequence is unacceptable. These are concrete
choices for review; this audit does not record approval on the user's behalf.

| Difference | Native workflow and consequence |
| --- | --- |
| D-1: profiles | Convert ordinary `.prf` profiles to Pkl and install Pkl. Keep the generated sibling schema with profiles. CLI source/include compatibility fragments remain supported. |
| D-2/3: history | Start independent SQLite/SHA-256 history; OCaml archives cannot initialize it. First reconcile the actual replicas. Do not share history between engines. Native history relocation uses validated aliases, with the limits above. |
| D-4: local transfer | Install `rsync` for local `rsync=true`, or select the built-in copy with `rsync=false`. A missing/failing executable fails the transfer. |
| D-5/10: remote executable | Install matching Go peers (currently protocol 0.13.0, archive schema 5). Source servers and socket transport cannot substitute. Version-suffixed executable lookup and protocol compatibility are independent checks. |
| D-9: SSH roots | Translate home-relative `ssh://host/dir` to a full absolute path. Native single slash means absolute; explicit `//` absolute roots work with both engines. |
| D-11: transfer and scheduling | Remote data uses verified full frames and tested prefix recovery, without Source deltas/content-reuse hints. Native serialized propagation can use more bandwidth and lower throughput. Source streaming/concurrency preferences do not reproduce Source's transport internals. |
| D-6/7: repeat | Keep the native scheduler in the foreground. Watcher backend/rescan controls are extensions with port-specific evidence. |
| D-8: temporary files | Retain the ignored Unison naming convention with random exclusive suffixes. External tools must not depend on Source's private counter values. |
| C-CLI-24/29: state tools | Native JSON dumps describe centralized client-side history; one pair lock protects it. They are not OCaml dump imports or remote per-host archives/locks. |

## Platform evidence

Required evidence is unprivileged Linux amd64, local replicas and real loopback
SSH in disposable Docker containers, with isolated state. Both distinct-UID
permission failures and successful unprivileged name mapping are exercised.
GUI, sockets, plugins, cross-implementation wire/archive reuse and macOS
resource forks are excluded. Windows, native macOS behavior, other filesystems,
successful privileged chown and other NSS implementations are unqualified.
Optional Watchman-rs was not requested; neither the default run nor historical
optional-lane evidence qualifies it for the final revision. CI is supplementary
and is not a prerequisite for these local gates.
