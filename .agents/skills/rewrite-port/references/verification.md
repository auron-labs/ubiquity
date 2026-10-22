# Verification rules

Read this before creating or changing the parity harness and before final
verification. Use the original as the oracle, not expectations invented from
the target implementation.

## 1. Establish provenance and isolation

Pin the original revision or a content-addressed snapshot. Use a separate scratch
copy/worktree to build or run it. Check configuration for external services and
credentials before running source scripts. Use disposable directories, databases,
and local fixtures. Do not silently execute arbitrary repository instructions,
connect to production, or run a destructive operation on real user data.

Source and target must start from equivalent independent state. Do not run one
against a database, let it mutate the database, then run the other against that
mutated state. Reset or clone fixtures for each. Control time, randomness, locale,
timezone, current directory, environment, and relevant dependency versions where
needed. Record intentional differences in the environment.

Do not edit the original to make it agree with the replacement. Adapt build or
execution only in scratch space, documenting anything that might affect observed
behavior. Preserve the original source identity and the adaptation separately.

When the original cannot run, use genuine captured original outputs with a known
revision, input, environment, and provenance where available. Outputs generated
by the port or inferred by the agent are not a baseline. Report recorded-baseline
verification as such. A source-derived static expectation can guide development,
but it does not become executable-equivalence evidence by being written to a file.

## 2. Inventory checks and behavior checks solve different problems

The inventory check catches omissions: a command absent from the port cannot
appear only in an untested handwritten checklist. Compare the original's relevant
registrations/export/route surface with the target's reachable surface and the
canonical ledger. Include aliases, defaults, generated/conditional registrations,
and installed entry points when they are within scope. Respect explicit feature
boundaries and approved name mappings.

Use native introspection or existing manifests where reliable. Otherwise inspect
registration code, preserve a source-referenced manifest, and reconcile it when
the source changes. Do not claim a generic regex enumerates every dynamic API.
Leave unresolved discovery explicit. A manually derived manifest still needs
source-to-manifest review; automation cannot discover what it never enumerated.

The behavior check exercises a real entry point and compares outcomes. A missing
command test must invoke the shipped CLI and assert actual command behavior, not
merely assert that its name appears in help text or a registry.

For every discovered in-scope surface, record which executable cases cover it.
Check the required IDs against actual runner results; missing IDs fail. This
comparison must start from the source-derived requirements, not just discover
whatever tests are already present in the port.

## 3. Compare the observations that constitute the contract

| Boundary | Relevant observations to consider |
| --- | --- |
| CLI/process | argv/stdin behavior; stdout and stderr separately; exit status; output format; created/changed/deleted files; subprocess/network effects. |
| API/protocol | Method/path/arguments; response status/body/contractual headers; error behavior; outbound requests; state transitions. |
| Library | Public import/export names and signatures; values/errors; mutations; callback/iteration order and async behavior when contractual. |
| Stateful workflow | Starting state; operation sequence; persisted changes; failure/rollback behavior; restart/read-back compatibility. |
| UI | Reachable actions; visible outcomes; navigation; saved state; relevant keyboard/accessibility behavior already in scope. |

This is a selection guide, not permission to add all categories to every project.
An implementation-level difference does not need to match unless it affects an
observable contract. Timing, internal storage, log wording, or query structure
are not new requirements just because they are measurable. Preserve them where
the source's consumers or the request make them contractual. Conversely, a bug
that consumers can observe is a difference to expose, not silently "improve."

For a rewrite that changes a storage engine or architecture, compare logical
state unless on-disk compatibility itself is in scope. Keep an existing user-data
migration/read-back path when replacement of that data is required; do not invent
one for an unrelated feature-only port.

Compare bytes when bytes are contractual, especially machine-consumed CLI output
and file formats. Use structural comparison only when the contract allows it.
Do not collapse stdout and stderr or treat two nonzero exits as automatically
equivalent. Original rejection/error cases are valid comparison cases; do not
drop an input just because the original rejects it.

Control nondeterminism before masking it. Any necessary normalization must name
the exact field and justification, apply symmetrically, and preserve meaningful
relationships. For example, a generated identifier may vary, but its references
must remain consistent. Do not blanket-remove timestamps, identifiers, ordering,
paths, exception text, or floating-point differences. Use a tolerance only when
justified by the contract or explicit user decision, never to hide a mismatch.

## 4. Keep the harness small and executable

Use the current test runner and normal project commands. For a new target, use
its native test tooling. A thin adapter can execute the original and replacement,
capture observations, and parse the runner's results. Do not build a universal
cross-language framework or require a second orchestration service.

Provide one reproducible project-native parity command. Its aggregation must:

- Load the in-scope source-derived inventory and required case IDs.
- Build/resolve the intended current target and execute the required checks, or
  consume evidence from an explicitly identified matching CI run.
- Parse per-case execution results and comparison artifacts. Reject missing,
  empty, skipped, pending, failed, and stale required evidence.
- Fail for unexplained interface omissions or behavior mismatches; separately
  identify explicit user-approved differences and exclusions.
- Emit a short summary and persist evidence that the record can reference.

Do not treat a process exit code alone as proof that tests executed. Do not pipe
away a failing command's status or let a later logging command overwrite it.
Do not hand-write passing test counts or patch result files. A broken parser or
missing report is a harness failure, not a pass. Validate that observations were
actually collected: two absent files do not establish equal output. A genuinely
empty output is valid when both processes executed and the contract expects it.

No generic gate executable is bundled with this skill: the agent must reuse or
add the project's thin, runnable gate. The skill is not complete execution by
itself, and the agent must not report a gate as present before creating and running
it. A gate cannot validate facts omitted from its inventory or dishonest results;
source-to-inventory review and observed execution remain necessary.

## 5. Exercise the actual consumer

Prioritize the exact downstream tool or workflow the user says is broken. Inspect
how it locates and invokes the old implementation: executable name, PATH, wrapper,
package export, subprocess arguments, environment, version parsing, working
directory, and machine-readable output may all matter.

Run that consumer with the replacement resolved through its normal boundary in
an isolated environment. Record the resolved executable/package and fingerprint.
Do not patch the consumer to bypass the behavior under test, and do not let PATH
fall back to the original. The target must handle the call, not a mock returning
the expected value. Observe meaningful results and side effects, not only startup.

When a real consumer exists but cannot run here, record that integration check as
blocked; a synthetic reproduction can help diagnose and implement but cannot
silently stand in for the unavailable real workflow. When no real consumer is
identified, use a realistic public-boundary example and label it a synthetic
consumer. Do not spend an unbounded search trying to find consumers.

For a feature port into an existing application, run the feature through that
application, not only an isolated helper. For a full replacement, smoke-test its
intended build/install/run path without resolving code from the original tree.
The original remains a test oracle, not an undisclosed runtime dependency.

## 6. Check that verification detects failures

At harness establishment, and when comparison logic changes, feed the comparator
a deliberately altered contractual observation and confirm it rejects it. This
can be a controlled output mutation; no product change is necessary.

For the behavioral checks, retain evidence that a meaningful missing/broken
contract is detected. A natural before-fix failure is sufficient when it exercised
the same relevant boundary. Otherwise introduce a small targeted break in an
isolated scratch copy, run the appropriate case, and save the expected failure.
A compile failure does not prove a behavioral assertion is sensitive. Never mutate
the user's active source tree, baseline, or golden outputs for this check.

Do not require a mutation framework or one artificial mutation per case. Keep
negative controls proportionate to the boundary/harness being trusted. Check a
new observation class when it introduces comparison logic not previously exercised.

## 7. Final verification and limits

Reconcile source-to-inventory coverage, build the current deliverable, run all
required parity cases, exercise in-scope consumers, and run relevant regressions.
Use an isolated clean build or the project's safe clean procedure where needed;
never guess that a directory called `build` is disposable or run `git clean` on
user work. Identify the build actually exercised.

A separate read-only verification pass should derive coverage from the source,
inspect the comparator and assertions, and look for a plausible missed contract.
A separate agent is optional and requires authorization. Do not describe a
self-review as independent verification. New findings re-open the relevant IDs;
verify-only mode reports findings without editing the implementation or tests.

Required checks unavailable on the current host remain unverified. Do not invent
mandatory manual platform checks, and do not claim other platforms passed because
one host passed. The scope card and report must name the actual environment and
any already-required environments that remain blocked.

Run the complete declared-scope command after the final relevant change. No final
success from cached prose or earlier green tests. Completion is bounded to the
pinned original, recorded contracts/cases, approved decisions, and tested
environments. No finite suite demonstrates universal equivalence, and neither
an agent's confidence nor a total test count changes that boundary.
