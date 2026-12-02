# Independent sync invariants

The scenario runner checks each engine independently of the other, on both the
local and the SSH lane. Every successful step rejects newly introduced
`.unison.*.tmp` files. Pre-existing user files with that name are not mistaken
for artifacts. Failed transfers may legitimately retain resumable staging;
existing fault-specific assertions apply.

Set `Step.Invariants = &selftest.Invariants{}` for a successful convergent step
(the zero value opts into all stronger checks):

* exact content/type/mode equality of replicas outside explicitly listed ignored
  paths/subtrees;
* overwritten or deleted regular-file bytes must exist in central backups, or
  the exact path must be listed in `Discard` as a deliberate resolution;
* a second run with the same flags must exit zero, have no reconcile decisions,
  and leave both trees unchanged.

Use explicit `Ignored` paths, not patterns; the checker does not duplicate
Unison's ignore parser. `Discard` is not inferred from arrows: that would allow
the implementation being tested to authorize its own data loss. Tests for
conflicts, noupdate, restricted paths, local backups or asymmetric permissions
need scenario-specific assertions, not a false universal convergence claim.
These checks deliberately remain opt-in for those semantics. New generators and
fault/qualification probes should enable them on their final recovery step.

`TestInvariantChecks` exercises the checker without either executable;
`TestSyncInvariants` exercises creation, backup and deletion over local and SSH
transports. This does not establish backup history completeness, xattr/ACL
idempotence, hard-link topology, or protection against concurrent source edits.
