# Parity state and resumption

Read this when creating, reconciling, or updating the parity record. The record
is persistent working state, not a substitute for execution.

## Keep one canonical record

Reuse a suitable existing record even if it is Markdown, YAML, or a different
JSON schema. Preserve stable IDs, decisions, source references, useful tests,
and evidence. Add missing fields incrementally. Do not copy all its state into
a second ledger or impose migration as a prerequisite to implementation.

For a new port, copy `assets/parity.template.json` from the skill directory to
`.porting/<name>/parity.json` in the target. Choose a stable name that identifies
the source and scope. Separate unrelated ports; do not overwrite another port's
record. Empty fields are unknown, not approved defaults. An empty template can
never satisfy the completion check.

Tests and fixture drivers belong in the project's usual test locations. Keep
run evidence under `.porting/<name>/evidence/<run-id>/` or the existing equivalent.
Record the location of external CI artifacts when used. Missing or expired
artifacts are not current evidence. Avoid duplicating large outputs; retain the
baseline fixtures and evidence needed to reproduce claims. Do not write secrets
into either versioned or shared evidence.

A readable summary may be generated from the canonical record, but must not
become a second independently edited source of status.

## Required information, regardless of storage format

| Area | Record |
| --- | --- |
| Intent | User request/authorization, feature or project scope, inclusions, exclusions, target stack/location, known consumers, supported targets, and required verification environments. |
| Baseline | Original repository/location, immutable revision, and content identity including any intentional source modifications. |
| Discovery | Reviewed registration/export/configuration surfaces, classification of out-of-scope surfaces, unresolved areas, and evidence for the latest completeness audit. |
| Contracts | Stable ID, observable behavior, original source references, target mapping, relevant dependencies, required case IDs, state, and evidence. |
| Decisions | Exact exclusion/deviation/scope change, reason, affected IDs, and the user's actual authorization reference. |
| Verification | Reproducible command, normalization rules, latest machine-produced report, fingerprints, environment, and per-case results/artifact references. |
| Resume | Next actionable IDs, concrete next action, blockers, and relevant implementation discoveries not evident from code. |

Do not create elaborate schema tooling. These fields can map onto an existing
format. For a new JSON record, the template supplies the top-level structure.
Use the following shape for an item (illustrative source references, not real
project evidence):

```json
{
  "id": "CLI-007",
  "contract": "config export emits the stored configuration and returns the original exit status",
  "source_refs": ["<source-revision>:src/commands/config.ts:registerExport:L84-L108"],
  "target_refs": [],
  "dependencies": ["CONFIG-001"],
  "case_ids": ["CLI-007-populated", "CLI-007-empty", "CLI-007-write-failure"],
  "status": "MISSING",
  "evidence": null,
  "decision_id": null,
  "note": "No reachable target command yet."
}
```

Choose cases from the real source; do not copy the illustrative cases as invented
requirements. A row's required cases collectively characterize that contract.
Every case needs meaningful assertions on its relevant observations. The same
executed case may cover several IDs when it genuinely asserts each behavior.

## States

| State | Meaning |
| --- | --- |
| `MISSING` | Required implementation or externally reachable integration is absent. |
| `IMPLEMENTED` | Code exists, but adequate current evidence is absent or incomplete. |
| `VERIFIED` | All required cases for this contract executed and matched the original in the declared environment, with current provenance. |
| `MISMATCHED` | Actual execution demonstrated an unexplained behavioral difference. |
| `BLOCKED` | A named dependency, permission, original executable, or environment prevents the required verification/work. |
| `STALE` | Earlier evidence exists but no longer covers the current relevant inputs. |
| `ACCEPTED_DIFFERENCE` | The user explicitly authorized a precise difference, and current tests demonstrate the approved behavior and characterize the old behavior. Not exact parity. |
| `EXCLUDED` | Explicitly outside the requested scope or excluded by the user; retain the reason and scope/decision reference. Not verified. |

Do not convert a failure into `EXCLUDED` because it is difficult. Broad source
surfaces outside a feature-only request can be classified in discovery instead
of creating thousands of excluded rows. For whole-project scope, removing a
previously required contract needs a user decision.

For recorded outputs with authentic original provenance, `VERIFIED` is allowed
only for that recorded comparison, and the report must prominently state
`recorded baseline`, not live execution. No executable/captured original evidence
means static analysis only: retain `IMPLEMENTED` or `BLOCKED`, never `VERIFIED`.

A status change to `VERIFIED` must be derived from runner evidence or an adapter
that parses it, not an agent typing a favorable status after inspecting code.
An accepted difference additionally requires its user decision. Intermediate
`MISSING`, `IMPLEMENTED`, and blocker notes can be maintained during development.

## Evidence and freshness

Keep machine results with case IDs and outcomes, original and target observation
artifacts, comparison results, exact commands, execution environment, and the
source/target/fixture/harness/contract identities they used. Existing runner
reports can supply this information; do not invent a replacement report system
when a small adapter suffices.

Use immutable revisions plus a content fingerprint of relevant dirty and
untracked files. Git HEAD alone is insufficient. Fingerprint build inputs,
entry-point/configuration wiring, manifests/lockfiles, tests, fixtures, and the
contract definitions; exclude generated results, logs, timestamps, and status
fields so updating evidence does not invalidate itself. Include relevant external
build configuration by reference or fingerprint. Record runtime/toolchain versions
in the environment. If precise dependency invalidation is uncertain, invalidate
conservatively rather than guessing an old pass still applies.

Do not build a new cache system to optimize this. During development, a freshly
executed affected check can replace stale evidence. Before final completion,
run the complete declared-scope check on the final relevant state. A report
referencing absent files or different inputs fails the freshness check.

Approved deviations change the acceptance contract, not the historical original
baseline. Keep the original observation and separately assert the user-approved
replacement behavior. Do not overwrite a golden file with the port's output.

## Resume procedure

1. Read the record and the working tree. Preserve pending edits. Resolve which
   source/scope the record represents; do not merge unrelated port records.
2. Confirm the pinned original. Do not follow a moving upstream branch silently.
   If the user requests an upstream update, record the new baseline and reconcile
   added, removed, and changed contracts before claiming parity with it.
3. Compare current relevant input identities with evidence. Invalidate affected
   claims; do not discard unaffected tests or rebuild the project from scratch.
4. Audit the source's external registrations against the inventory. Add genuinely
   missing contracts with new IDs. Keep old IDs; record replacements explicitly.
5. Re-run claims that lack trustworthy executed evidence. Old tickets saying
   "done" do not establish either implementation or verification.
6. Select the next actionable missing, mismatched, stale, or unverified contract.
   Continue implementation unless the invocation is audit/verify/status only.
7. Update the checkpoint as work progresses. On handoff, leave an exact next
   action and reason for any blocker, not a new high-level plan.

Already verified work stays reusable only while its evidence is current. A
record that says everything passed does not excuse a fresh whole-scope check
before a new final completion claim.

## Counts and completion

Count required contracts separately from exclusions and approved differences.
Report the states of all required rows, not merely a percentage of rows that
happen to have tests. Required case sets must be nonempty and all their relevant
assertions must actually execute. Pending cases never count as covered.

Discovery coverage and behavioral verification are different measures. An open
inventory makes a global completeness claim invalid, even when every known row
passes. `VERIFIED` is bounded to recorded cases, observations, and environments;
it is not a mathematical proof of every possible execution.

Final results may be `declared-scope checks passed` or `passed with approved
differences` only when discovery is reconciled, every required contract has
adequate current evidence, real consumers within scope have passed, and no
required check is missing, blocked, skipped, stale, or mismatched. When the
original could not run, label the result as recorded-baseline verification and
state the missing live comparison. Static-only review cannot satisfy this gate.
